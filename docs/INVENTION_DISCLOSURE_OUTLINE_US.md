# Technical invention disclosure outline (US)

This document is a **template for inventors** to complete and provide to a **US patent attorney or agent**. It is **not legal advice** and does not replace professional counsel. Remove or adapt sections that do not apply.

A draft **Background of the Invention** (patent-style) is in **[`BACKGROUND_OF_INVENTION.md`](BACKGROUND_OF_INVENTION.md)**—your counsel should revise it after prior-art search.

---

## 1. Administrative

| Field | Your answer |
|--------|-------------|
| **Working title of invention** | e.g. Host-based TLS plaintext inspection with eBPF-assisted capture and policy matching |
| **Inventor(s)** | Full legal name, residence, employer (if any) |
| **Contributors** (non-inventors) | Name / role |
| **First conception date** (best estimate) | |
| **First reduction to practice** (best estimate) | e.g. first working code, first demo |
| **Employment / assignment** | Who owns the IP (employer agreement, founder agreement) |

---

## 2. Problem statement (prior art / gap)

- **Technical problem:** e.g. Need to detect sensitive data in **outbound TLS** from processes using **OpenSSL** without terminating TLS in a separate proxy for every workload.
- **Limitations of known approaches:** e.g. Network DLP on ciphertext; proxy-only inspection misses traffic that does not pass a defined proxy; naive per-chunk scanning misses patterns split across **multiple `SSL_write` calls** (e.g. HTTP/2 framing).
- **Objective:** e.g. Observe plaintext at the **TLS write boundary**, accumulate context in userspace, match policy, log **redacted** alerts; optionally **kernel-side** enforcement under strict constraints.

---

## 3. Summary of the invention (short)

**3–8 sentences:** What runs where (Linux host, eBPF/userspace split), what is hooked (**`SSL_write`** / `libssl`), how data moves (**ring buffer** / per-PID state), how matching works (**rolling buffer** + **Aho–Corasick** / shared policy engine), what gets logged, and what optional **blocking** does in-kernel vs at an **HTTP edge** component.

---

## 4. System context

- **Deployment:** e.g. DaemonSet / privileged container / bare metal; GKE/AKS/EKS constraints if relevant.
- **Trust boundaries:** What is trusted (kernel, agent), what is not (user processes, network).
- **Optional second component:** HTTP **edge** service that applies the **same policy document** to **HTTP request bodies** after TLS is terminated elsewhere (e.g. `spectral-edge`).

---

## 4a. Codebase facts (mirror of [`BACKGROUND_OF_INVENTION.md`](BACKGROUND_OF_INVENTION.md))

Use this section to **fill** §§5–6 with concrete references. It reflects the **Spectral Mesh** repository as a **reference implementation**—not a claim chart.

| Topic | Representative paths / symbols | Representative parameters (verify in source) |
|--------|----------------------------------|-----------------------------------------------|
| **Discovery & attach** | `main.go` — `discoverAndAttach`, `procRootFromEnv`, map `attachedLibs` keyed by host library path | Periodic tick **10s** (`time.NewTicker` + goroutine with `discoverAndAttach` and `roll.PruneDead`) |
| **BPF uprobe** | `bpf/scrubber.c` — `SEC("uprobe/SSL_write")` `probe_ssl_write` | Copy up to **512** bytes from user buffer per event into ringbuf event `data[]`; `bpf_probe_read_user` |
| **Ring buffer / drops** | `bpf/scrubber.c` — `events` ringbuf map, `ringbuf_drops` per-CPU counter | Reserve failure increments drops; userspace reads via `ringbuf.Reader` (`main.go`) |
| **Block path in BPF** | `bpf/scrubber.c` — `block_patterns`, `block_enabled`, `match()` with `MAX_BLOCK_PAT_LEN` / `MAX_HAY_SCAN` | Up to **8** patterns (`MAX_BLOCK_PATTERNS`); short patterns to fit **verifier** budget; optional `bpf_probe_write_user` zeroing with bounded chunk loop (`WIPE_CHUNKS`) |
| **Block sync from policy** | `block_bpf.go` — `syncBlockBPF`; `internal/policy` — `MaxBlockPatternsInBPF` (=8), `MaxBlockPatternBytes` (=16), `BlockRulesForBPF` | Userspace pushes subset of **block** rules into BPF maps when blocking enabled |
| **Rolling buffer + match** | `internal/rollbuf` — `MaxRollBytes` = **4096**, `AppendChunk`, `PruneDead` | Per-PID aggregation across `SSL_write` chunks before `Scan` |
| **Policy engine** | `internal/policyengine` — `Engine`, `New`, `Scan`; Cloudflare **Aho–Corasick** matcher | Same `Scan` API used by host and edge |
| **Policy document** | `internal/policy`, `policy.example.json` | Schema version, rules with `id`, `pattern`, `severity`, `action` |
| **Reload** | `main.go` — SIGHUP handler; `syncBlockBPF` on reload | BPF block maps re-synced with `policyengine.New` output |
| **Metrics** | `metrics.go` | e.g. `spectral_mesh_ringbuf_*`, `spectral_mesh_policy_*`, uprobe attach counters |
| **HTTP edge** | `cmd/spectral-edge/` — `main.go`, `mux.go`, `http_ratelimit.go` | Buffered body, default **max-body** flag (order **4 MiB** in CLI); `sensor_kind: edge` in `policy_alert` logs |

---

## 5. Detailed embodiment — host sensor (mesh)

For each bullet, refer to **your implementation** (module/file names optional for the attorney).

### 5.1 Discovery & attachment

- How **`libssl.so`** is found (e.g. **`/proc/.../maps`** scan, inode / path resolution).
- How **uprobes** attach to **`SSL_write`** (once per library inode / deduplication).
- Periodic rediscovery (e.g. interval) and handling new processes.

**Repository (this project):** `main.go` — scan `$HOST_PROC` (default `/proc`) / `*/maps` for `libssl.so`, build `hostLibPath` under process root, `link.OpenExecutable` + `Uprobe("SSL_write", ...)`, cache `attachedLibs[hostLibPath]`; rediscovery and **`roll.PruneDead`** on **10s** tick (same goroutine as discovery).

### 5.2 Kernel / BPF path

- Role of **eBPF** program: e.g. **ring buffer** event, max copy size per event, PID/`comm`, optional **block** patterns and **buffer overwrite** when enabled.
- Maps used (ringbuf, block patterns, counters if any).
- **CO-RE / BTF** assumptions (Linux, `vmlinux.h`).

**Repository (this project):** `bpf/scrubber.c` — ringbuf submission with `pid`, `comm`, `data_len`, `data[512]`; `bpf/scrubber.c` + `bpf_load.go` / bpf2go-generated `SpectralObjects`; optional `block_enabled` + `block_patterns` match then **`bpf_probe_write_user`**; `tls_blocked_writes` counter; `go generate` targets **amd64** / **arm64**; BTF header `bpf/vmlinux.h`.

### 5.3 Userspace path

- Reading **ring buffer** events; assembling **per-PID rolling buffer** across chunks; **Aho–Corasick** (or equivalent) matching on rolling buffer vs naive full-stream.
- **Redaction** of matched regions in logs; optional **dedupe**, **allowlist** (`comm` prefix), **alert rate limits** (global / per-PID / time window).
- Optional **SHA-256** of buffer (if used)—note privacy tradeoff.

**Repository (this project):** `main.go` — `ringbuf.NewReader`, decode `SpectralEvent`, `roll.AppendChunk(pid, chunk)`, `polHolder.Load().Scan(buf)`; `internal/policyengine` + `internal/rollbuf.MatchRuleIndices` for redaction; `internal/dedupe`, `internal/allowlist`, alert limiter flags (`-alert-*`).

### 5.4 Policy

- **Policy document** format (schema version, rules: id, pattern, severity, action).
- **Reload** without restart (e.g. **SIGHUP**); sync of **block-capable** rules into BPF when blocking enabled.

**Repository (this project):** `internal/policy` — `LoadDocument`, validation including block pattern length vs BPF; **SIGHUP** in `main.go` reloads document, rebuilds `policyengine.Engine`, calls `syncBlockBPF` when `-enable-bpf-blocking`.

### 5.5 Observability

- **Metrics** (Prometheus): list representative metric names and what they measure.
- **Logs:** structured **`policy_alert`** fields (e.g. `sensor_kind`, rule ids, redacted preview, BPF flags).

**Repository (this project):** `metrics.go` — register mesh counters/histograms; JSON logs via `slog` including **`policy_alert`** and BPF-related fields (`bpf_blocking_enabled`, etc.).

---

## 6. Detailed embodiment — network edge (optional but distinct)

- **Input:** HTTP **request** body (max size, buffering, **413** if over limit).
- **Same policy engine** as host sensor; differences: **`sensor_kind`**, no kernel blocking; optional **403** when rule says block and flag set.
- **Reverse proxy** to **upstream** after scan; optional **response-body** scan (content-type / size limits).
- **Auth** (API key, Bearer), **trusted proxy CIDRs** for **client IP**, **HTTP rate limit** per IP, **dedupe** keyed by client IP + rule.
- **Metrics / logs** parallel to mesh but edge-specific counters.

**Repository (this project):** `cmd/spectral-edge/main.go` — `policy.LoadDocument`, `policyengine.New`, `newEdgeMux`; `mux.go` — scan/proxy handlers, `logEdgeAlert` sets **`sensor_kind: edge`**, **`bpf_blocking_enabled: false`**; `auth.go`, `http_ratelimit.go`, `clientip.go`; optional `-upstream`, `-scan-responses`; Prometheus counters prefixed `spectral_edge_*`.

---

## 7. Figures (attach or describe)

Attorneys often use numbered figures. Suggested minimum:

1. **Block diagram:** client processes → **libssl** → uprobe → BPF → ringbuf → userspace matcher → logs/metrics.
2. **Data flow:** chunk sequence across multiple **`SSL_write`** calls → **rolling buffer** → match.
3. **Optional:** edge deployment: TLS terminator → **spectral-edge** → upstream LLM API.
4. **Optional:** policy reload and BPF sync for block rules.

*(Rough architecture diagrams from project docs are a good start.)*

---

## 8. Novelty / differentiation (your view — attorney will verify)

List **specific technical points** you believe differ from **generic** DLP / eBPF tutorials:

- Example: Per-PID **rolling buffer** + multi-chunk **substring** matching for **HTTP/2-sized** TLS records.
- Example: **Discovery** cadence + **inode-level** uprobe deduplication.
- Example: **Shared policy schema** and matcher for **eBPF path** and **HTTP edge** path.
- Example: **BPF** limited **haystack** scan + **userspace** alignment for blocking (describe accurately—if applicable).

**Prior art you already know:** papers, patents, products (Cilium, Falco, commercial DLP). Be honest—your attorney will search anyway.

---

## 9. Alternatives & extensions (broaden claim scope later)

- Other TLS libraries (if **not** implemented, say “not implemented; possible future work”).
- Other arch targets (**amd64/arm64** today, etc.).
- SaaS **control plane** (tenant id, metering)—only if part of the **claimed** system.

---

## 10. Public disclosure (critical for US timing)

| Event | Date | Evidence (link, commit, talk) |
|--------|------|-------------------------------|
| Public Git repo | | |
| Public docs / README | | |
| Conference / blog | | |
| Offer for sale / pilot | | |

Ask your attorney how this interacts with **grace period** (e.g. **35 USC § 102(b)(1)**) and **first inventor to file**—**do not assume** you have unlimited time after public disclosure.

---

## 11. Open-source / third-party code

| Component | License | Repository / version |
|-----------|---------|------------------------|
| e.g. cilium/ebpf | | |
| e.g. Prometheus client | | |
| Kernel / BPF toolchain | | |

Note anything **copyleft** that might affect **distribution** strategy (counsel reads your repository `LICENSE`).

---

## 12. Commercial embodiments

- **On-prem** vs **hosted** edge; **per-seat** vs **usage**—optional for business context; claims may still focus on **technical** features.

---

## 13. Questions for counsel (you fill before meeting)

- Subject-matter risk under **Alice** / **§ 101** for your claims—how to frame **technical improvement** (e.g. kernel/userspace cooperation, memory/latency tradeoffs).
- **Provisional** vs **non-provisional** strategy and **priority** claim to later improvements.
- Whether to file on **mesh only**, **edge only**, or **system + method** combinations.

---

## Related project documentation

- [`README.md`](../README.md) — high-level product description
- [`BACKGROUND_OF_INVENTION.md`](BACKGROUND_OF_INVENTION.md) — patent-style background (code-informed); **§4a** above mirrors its technical points with paths
- [`docs/EDGE_VS_MESH.md`](EDGE_VS_MESH.md) — edge vs host sensor
- [`docs/EDGE_THREAT_MODEL.md`](EDGE_THREAT_MODEL.md) — trust boundaries (`spectral-edge`)
- [`docs/POLICY_MESH_AND_EDGE.md`](POLICY_MESH_AND_EDGE.md) — shared policy JSON
