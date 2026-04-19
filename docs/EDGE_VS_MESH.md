# spectral-edge vs spectral-mesh

Both components share **`internal/policy`**, **`internal/policyengine`**, and the same **policy JSON** and **`policy_alert`** log shape. They differ in **where** data is observed and **what** runtime requires.

## At a glance

| | **spectral-edge** | **spectral-mesh** |
|---|-----------------|-----------------|
| **Runtime** | Any OS supported by Go; **no CGO**, **no eBPF** | **Linux** only; **eBPF** + **libssl** uprobes; **CGO** |
| **Traffic path** | HTTP(S) **after** TLS termination (LB, ingress, sidecar) | **Outbound TLS** from processes using **OpenSSL `SSL_write`** on the **same host** |
| **Data seen** | HTTP **request bodies** (and optional **response** bodies with **`-scan-responses`**) | **Cleartext TLS write buffers** (may include HTTP/2 chunks, not only JSON) |
| **Blind spots** | Anything that does not hit this HTTP hop | Apps not using probed **libssl**, static TLS, other hosts, traffic not leaving the node |
| **Blocking** | HTTP **403** when **`-reject-on-block-rule`** and rule `action: block` | Optional **eBPF buffer wipe** (**`-enable-bpf-blocking`**) before send |
| **Logs** | `sensor_kind: edge`, `bpf_blocking_enabled: false` | `sensor_kind` host / mesh semantics; BPF flags reflect kernel path |
| **Typical deployment** | Sidecar, small VM, reverse-proxy tier | Kubernetes node / VM running workloads with **libssl** |

## When to prefer spectral-edge

- TLS is already terminated at a **gateway** and you can steer **HTTP** to a dedicated inspector.
- You need **macOS/Windows dev** parity for policy testing without Linux eBPF.
- You want **minimal ops** (single static binary or small container, no kernel version/BTF concerns).

## When to prefer spectral-mesh

- You must see **all TLS writes** from eligible processes on a **host**, without changing application HTTP routing.
- You need **kernel-adjacent** enforcement options (with full understanding of **`docs/PACKAGING.md`** and BPF constraints).

## Using both

Many deployments use **mesh on nodes** for broad coverage and **edge** at the **ingress** for consistent policy on **aggregated** API traffic. Alerts may overlap for the same logical request if both paths see related data—tune **dedupe**, **allowlists**, and **routing** to avoid alert fatigue.

For a single **policy.json** shared between binaries and field-by-field differences, see **[`POLICY_MESH_AND_EDGE.md`](POLICY_MESH_AND_EDGE.md)**. For edge production defaults (auth, **`X-Forwarded-For`**, HTTP rate limits), see **[`EDGE_PRODUCTION.md`](EDGE_PRODUCTION.md)**.
