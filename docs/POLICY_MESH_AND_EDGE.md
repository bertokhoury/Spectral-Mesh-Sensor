# Unified policy: mesh and edge

`spectral-mesh` and `spectral-edge` use the **same policy document format** and the same Go packages (**`internal/policy`**, **`internal/policyengine`**). One file can feed both components when you run them in parallel.

## Policy file

- **Schema:** `schema_version` and **`rules`** with `id`, `pattern`, `severity`, and `action` (`observe` or `block`). Legacy `{"patterns":["..."]}` is still accepted.
- **Example:** [`policy.example.json`](../policy.example.json) at the repo root.
- **Reload:** Send **`SIGHUP`** to either process to reload **`-policy`** from disk (when a file path is set). `spectral-edge` without `-policy` uses built-in defaults and cannot hot-reload policy via SIGHUP.

## What stays identical

| Concern | Behavior |
|--------|----------|
| Matching | Aho–Corasick over the same rule set; **`policy_alert`** log line shape is aligned (rule ids, severity, action, redacted preview options). |
| Allowlist file | One JSON file may include both **`comm_prefixes`** (host sensor) and **`user_agent_prefixes`** (edge). Each binary only reads the fields it uses. |
| Dedupe / alert caps | Same ideas: sliding windows for alert volume; keys differ (**PID+rule** vs **client IP + rule** on edge—see [`EDGE.md`](EDGE.md)). |

## What differs by component

| Topic | `spectral-mesh` | `spectral-edge` |
|--------|-----------------|-----------------|
| **Data path** | Outbound TLS plaintext via OpenSSL **`SSL_write`** (eBPF + userspace rolling buffer). | HTTP **request** body (and optional **response** body with **`-scan-responses`**) after TLS is terminated elsewhere. |
| **`sensor_kind`** | Host / mesh semantics. | **`edge`**. |
| **`bpf_blocking_enabled`** | Reflects **`-enable-bpf-blocking`**. | Always **false**; blocking is HTTP **403** with **`-reject-on-block-rule`**, not kernel wipe. |
| **Blind spots** | Apps not using probed **libssl**, traffic not leaving the node, etc. | Traffic that never hits this HTTP hop. |

For a feature-level comparison, see **[`EDGE_VS_MESH.md`](EDGE_VS_MESH.md)**.

## Using both together

Many teams run **mesh on nodes** for broad host coverage and **edge at ingress** for consistent scanning of API traffic behind a load balancer. The same **`policy.json`** can be mounted into both; tune **dedupe**, **allowlists**, and routing so duplicate **`policy_alert`** lines for one logical request do not overwhelm operators.

Operational defaults and auth patterns for edge-only production are in **[`EDGE_PRODUCTION.md`](EDGE_PRODUCTION.md)**.
