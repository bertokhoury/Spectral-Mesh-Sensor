# Background of the Invention

**Disclaimer:** This document is a **draft** in the style of a U.S. patent specification **Background** section. It is **not legal advice**. Technical descriptions below are informed by the **Spectral Mesh** reference implementation in this repository; they are **illustrative** and must be **edited by a registered U.S. patent practitioner** after a **prior-art search** so as not to inadvertently characterize prior art inaccurately or to admit limitations that affect claim scope.

---

## Field

The present disclosure relates generally to **data loss prevention**, **monitoring of cleartext associated with outbound TLS operations on an endpoint**, and **policy-driven pattern matching** under resource and safety constraints. Particular embodiments concern **Linux** hosts using **extended Berkeley Packet Filter (eBPF)** facilities, **uprobe**-based attachment to **dynamic-linker–visible TLS library routines** (e.g., OpenSSL **`SSL_write`**), coordination between **kernel-side** capture or enforcement and **userspace** policy evaluation, and **consistent policy semantics** when similar inspection is performed at an **HTTP edge** after TLS termination.

---

## Limitations of conventional approaches

**Network-centric inspection.** TLS payloads are typically **opaque** on the wire. Appliances that decrypt traffic often require **traffic to traverse** a designated proxy or key escrow architecture. Such designs may **not observe** flows that bypass the appliance, may **not cover** all host-originated egress, and may introduce **operational dependencies** (availability, latency, key management).

**Endpoint inspection without cryptographic boundary fidelity.** Instrumentation that applies only at the **application** layer may miss cleartext produced through **shared libraries** (e.g., `libssl.so`) when those paths are not uniformly wrapped. Approaches that depend on a **single** TLS API may fail to generalize across **dynamically linked** versus **statically linked** stacks.

**Fragmented cleartext.** Cleartext for a single logical message may be emitted through **multiple** write calls into a TLS stack. Inspection that operates **independently on each call** with **no cross-call context** can fail to detect sensitive substrings **split across chunk boundaries**—a situation that can arise with **small write sizes** or **multiplexed protocols**.

**Kernel versus userspace policy richness.** **Kernel** programs are subject to **verifier** and **instruction-budget** constraints that limit arbitrary string matching and rule complexity. **Userspace** can host richer matchers (e.g., multi-pattern automata) but cannot, by itself, observe or modify **user buffers** in another process without a **kernel-assisted** mechanism. A **naive** split—full policy in userspace with **no** aligned kernel path—may complicate **optional** enforcement that must act **before** ciphertext is emitted.

**Heterogeneous deployment.** Organizations may terminate TLS at a **load balancer** or **ingress** while still requiring **host-level** assurance. Maintaining **parallel, divergent** policy engines increases **drift** and operational cost.

---

## Technical challenges addressed by representative embodiments (code-informed)

The following challenges are motivated by **design tensions** reflected in a **host sensor** and **HTTP edge** architecture such as that in this repository. They are stated as **technical problems**, not as admissions of novelty or non-obviousness.

### 1. Discovering attach points for dynamically linked TLS stacks

On Linux, processes that map **`libssl.so`** expose library paths via **`/proc/<pid>/maps`**. A **practical** attach strategy may **scan** process listings under a configurable **proc root**, resolve **`SSL_write`** (or equivalent) symbols, and attach **uprobes** **once per shared library inode** to avoid redundant probes as processes are created or replaced. A **periodic** discovery pass may **attach** to newly loaded libraries and **prune** state for processes that no longer exist.

### 2. Bounded kernel capture with userspace reassembly for full-policy matching

Kernel-side tracing may copy a **bounded** number of bytes per call from the **`SSL_write`** user buffer (e.g., on the order of **hundreds** of bytes per event) into an **eBPF ring buffer** for delivery to userspace, while tracking **metadata** such as process identifier and short command name. Because a **single** event may not contain an entire sensitive token, a **userspace** component may maintain a **rolling buffer** of recent cleartext **per process** (e.g., capped at a few **kilobytes**), **append** successive chunks, and run a **multi-pattern** matcher (e.g., **Aho–Corasick**) over the **aggregated** buffer so that patterns **spanning chunk boundaries** remain detectable.

### 3. Ring-buffer backpressure and observability

When the ring buffer cannot reserve space for an event, the system may increment a **per-CPU** or aggregate **drop** counter and expose the condition via **metrics** so operators can **size** buffers or reduce load. This addresses **lossy** capture under burst traffic.

### 4. Dual-path enforcement: full policy in userspace, constrained matcher in-kernel for optional blocking

**Full** policy documents may include **many** rules with **variable** pattern lengths and severities. A **kernel** program may support only a **subset** of **block**-eligible rules—e.g., a **small** maximum number of patterns and a **short** maximum pattern length—so that **substring search** and **buffer modification** remain within **verifier** limits. **Userspace** may evaluate **complete** policy (including **observe** rules) on the **rolling buffer**, while **kernel** maps may be **synchronized** from a selected subset of **block** rules when **kernel-side blocking** is enabled. **Optional** enforcement may overwrite bytes in the **user** outbound buffer (e.g., via **`bpf_probe_write_user`**) when a **short** in-kernel pattern match succeeds, with **iteration** bounded to satisfy the verifier.

### 5. Policy reload and synchronization

When policy is **reloaded** at runtime (e.g., via **signal**), **userspace** may **atomically** swap an immutable matcher while **re-syncing** kernel **block** maps so that **observe** behavior and **optional** kernel enforcement **track** the same policy revision where applicable.

### 6. Edge path with shared policy semantics

Where TLS is **terminated** upstream, an **HTTP** service may buffer **request bodies** (subject to a **maximum** size), apply the **same** policy engine and **alert** semantics as the host sensor for **cleartext** bodies, and optionally **reverse-proxy** to an origin. This **reduces** policy **divergence** between **host-observed** TLS writes and **ingress-observed** HTTP content.

---

## Need for improvement

Accordingly, there exists a need for **improved** methods and systems that combine **kernel-assisted** capture (and **optional** constrained enforcement) with **userspace** **multi-chunk** policy evaluation; **efficient** attachment to **dynamic** TLS libraries on **Linux**; **observable** handling of **capture backpressure**; and **consistent** policy handling across **host** and **edge** inspection paths.

---

## Note for drafting counsel

- Replace generic “related art” discussion with **citations** after search.  
- Align **Background** language with **claims** so as **not** to disclaim subject matter unintentionally.  
- Cross-reference **[`INVENTION_DISCLOSURE_OUTLINE_US.md`](INVENTION_DISCLOSURE_OUTLINE_US.md)** for detailed embodiment lists and **figures**.  
- **Repository mapping (non-exhaustive):** `main.go`, `bpf/scrubber.c`, `block_bpf.go`, `internal/policyengine/`, `internal/rollbuf/`, `internal/policy/`, `cmd/spectral-edge/`.
