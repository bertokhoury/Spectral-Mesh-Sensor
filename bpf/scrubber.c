// +build ignore
#include "vmlinux.h"
#if defined(__TARGET_ARCH_arm64)
#include "user_pt_regs_arm64.h"
#endif
#include <bpf/bpf_helpers.h>
#include <bpf/bpf_tracing.h>

char __license[] SEC("license") = "GPL";

#define MAX_BLOCK_PATTERNS 8
/*
 * Map slot size (userspace fills pattern + len). Matching only uses the first
 * MAX_BLOCK_PAT_LEN bytes and scans a small haystack window so the BPF verifier
 * stays under its ~1M instruction budget (nested 256×64 loops exhaust it).
 */
#define MAX_BLOCK_PAT_LEN 16
#define MAX_BLOCK_START 16
#define MAX_HAY_SCAN (MAX_BLOCK_START + MAX_BLOCK_PAT_LEN)
/* Max bpf_probe_write_user calls per hit; must cover max bytes we copy (512). */
#define WIPE_CHUNKS 8

struct {
    __uint(type, BPF_MAP_TYPE_RINGBUF);
    __uint(max_entries, 1 << 24);
} events SEC(".maps");

struct {
    __uint(type, BPF_MAP_TYPE_PERCPU_ARRAY);
    __uint(max_entries, 1);
    __type(key, __u32);
    __type(value, __u64);
} ringbuf_drops SEC(".maps");

struct pattern_entry {
    char data[64];
    __u32 len;
};

struct {
    __uint(type, BPF_MAP_TYPE_ARRAY);
    __uint(max_entries, MAX_BLOCK_PATTERNS);
    __type(key, __u32);
    __type(value, struct pattern_entry);
} block_patterns SEC(".maps");

struct {
    __uint(type, BPF_MAP_TYPE_ARRAY);
    __uint(max_entries, 1);
    __type(key, __u32);
    __type(value, __u32);
} block_enabled SEC(".maps");

struct {
    __uint(type, BPF_MAP_TYPE_PERCPU_ARRAY);
    __uint(max_entries, 1);
    __type(key, __u32);
    __type(value, __u64);
} tls_blocked_writes SEC(".maps");

struct event {
    __u32 pid;
    __u32 data_len;
    char comm[16];
    char data[512];
};

struct event *unused __attribute__((unused));

static __always_inline int match(const char *hay, int hlen, const char *ne, int nlen) {
    int i, j;
    if (nlen <= 0 || nlen > MAX_BLOCK_PAT_LEN)
        return 0;
    if (hlen < nlen)
        return 0;
    if (hlen > MAX_HAY_SCAN)
        hlen = MAX_HAY_SCAN;
    int max_i = hlen - nlen;
    if (max_i > MAX_BLOCK_START - 1)
        max_i = MAX_BLOCK_START - 1;
#pragma clang loop unroll(disable)
    for (i = 0; i <= max_i; i++) {
        int ok = 1;
#pragma clang loop unroll(disable)
        for (j = 0; j < nlen; j++) {
            if (hay[i + j] != ne[j]) {
                ok = 0;
                break;
            }
        }
        if (ok)
            return 1;
    }
    return 0;
}

SEC("uprobe/SSL_write")
int BPF_UPROBE(probe_ssl_write, void *ssl, const void *buf, int num) {
    if (num <= 0)
        return 0;

    struct event *e = bpf_ringbuf_reserve(&events, sizeof(struct event), 0);
    if (!e) {
        __u32 k = 0;
        __u64 *c = bpf_map_lookup_elem(&ringbuf_drops, &k);
        if (c)
            (*c)++;
        return 0;
    }

    e->pid = bpf_get_current_pid_tgid() >> 32;
    bpf_get_current_comm(&e->comm, sizeof(e->comm));

    int read_len = num < 512 ? num : 512;
    e->data_len = (__u32)read_len;
    if (bpf_probe_read_user(e->data, read_len, buf))
        read_len = 0;

    __u32 k0 = 0;
    __u32 *be = bpf_map_lookup_elem(&block_enabled, &k0);
    if (be && *be && read_len > 0) {
        int pi;
#pragma clang loop unroll(disable)
        for (pi = 0; pi < MAX_BLOCK_PATTERNS; pi++) {
            __u32 pk = pi;
            struct pattern_entry *pe = bpf_map_lookup_elem(&block_patterns, &pk);
            if (!pe)
                continue;
            __u32 plen = pe->len;
            if (plen == 0 || plen > MAX_BLOCK_PAT_LEN)
                continue;
            if (!match((const char *)e->data, read_len, pe->data, (int)plen))
                continue;
            /*
             * Fixed iteration cap (WIPE_CHUNKS): an unbounded while(remain) makes the
             * verifier exceed its ~1M processed-instruction budget.
             */
            __u32 wipe_len = (__u32)(num < 512 ? num : 512);
            __u32 remain = wipe_len;
            __u32 pos = 0;
            int w;
#pragma clang loop unroll(disable)
            for (w = 0; w < WIPE_CHUNKS; w++) {
                if (remain == 0U)
                    break;
                unsigned char z[64] = {};
                /*
                 * Verifier rejects R3=0 and mis-tracks min(chunk) for a single
                 * "min(remain,64)" value. Use a constant 64 for full chunks;
                 * tail writes use remain with an explicit remain<64 guard.
                 */
                if (remain >= 64U) {
                    bpf_probe_write_user((void *)((long)buf + (long)pos), z, 64U);
                    pos += 64U;
                    remain -= 64U;
                } else {
                    /*
                     * Variable third arg to bpf_probe_write_user is inferred as [0,511]
                     * (same class as read_len). Use only constant sizes: 64 above, 1 here.
                     */
                    __u32 tail = remain;
                    __u32 i;
#pragma clang loop unroll(disable)
                    for (i = 0; i < 63; i++) {
                        if (i >= tail)
                            break;
                        unsigned char z1 = 0;
                        bpf_probe_write_user((void *)((long)buf + (long)pos + (long)i), &z1, 1U);
                    }
                    pos += tail;
                    remain = 0U;
                }
            }
            __u64 *tb = bpf_map_lookup_elem(&tls_blocked_writes, &k0);
            if (tb)
                (*tb)++;
            break;
        }
    }

    bpf_ringbuf_submit(e, 0);
    return 0;
}
