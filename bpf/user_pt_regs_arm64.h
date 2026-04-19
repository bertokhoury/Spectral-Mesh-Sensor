/*
 * AArch64 struct user_pt_regs (UAPI layout). Required when compiling BPF for
 * __TARGET_ARCH_arm64 while bpf/vmlinux.h was generated from an x86 host: libbpf's
 * BPF_UPROBE macros dereference this struct, and a forward declaration is not enough.
 *
 * Layout matches Linux arch/arm64/include/uapi/asm/ptrace.h (kernel UAPI).
 */
#if defined(__TARGET_ARCH_arm64)

struct user_pt_regs {
	__u64 regs[31];
	__u64 sp;
	__u64 pc;
	__u64 pstate;
};

#endif
