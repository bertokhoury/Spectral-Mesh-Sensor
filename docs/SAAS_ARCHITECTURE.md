# Managed SaaS: target architecture

This document describes a **plausible architecture for a managed Spectral Mesh service**—multi-tenant, API-driven, and operable at SaaS scale. The open-source repository today ships **data-plane** primitives (`spectral-mesh`, `spectral-edge`) and policy libraries; a full SaaS adds a **control plane**, **tenant isolation**, **metering**, and **governance** around those primitives.

It is a **design draft** for internal planning and investor or customer conversations, not a commitment to ship every component as named.

## Goals

| Goal | Implication |
|------|-------------|
| **Multi-tenancy** | Every request, policy object, and log line must be attributable to a **tenant** (customer org). |
| **Least privilege** | Admins, automation, and workloads get **scoped** credentials; no shared global API key across customers. |
| **Metered usage** | The platform emits **usage events** suitable for billing and capacity planning (see [Metering](#metering-and-billing-events)). |
| **Trust** | Clear boundaries for **where data is decrypted, scanned, and stored**; alignment with **[`EDGE_THREAT_MODEL.md`](EDGE_THREAT_MODEL.md)** for edge inspection. |
| **Operability** | **Status**, **audit logs**, and **per-tenant quotas** so one customer cannot starve others. |

## Logical architecture

```mermaid
flowchart TB
  subgraph customer["Customer environments"]
    Mesh["spectral-mesh agents\n(Linux / eBPF)"]
    CNI["Optional: customer VPC\ningress to hosted edge"]
  end

  subgraph hosted["Provider cloud"]
    CP["Control plane\nAPI + console + IAM"]
    PE["Policy + config service\nversioned policy blobs"]
    EdgePool["Hosted spectral-edge pool\n(multi-tenant or dedicated)"]
    Meter["Metering + billing pipeline"]
    Store["Alert / audit store\n(time-series + object store)"]
    Obs["Observability\n(metrics, tracing, SLO)"]
  end

  Admin([Customer admins])
  Apps([Customer apps / APIs])

  Admin -->|HTTPS / SSO| CP
  CP --> PE
  CP --> Meter
  Mesh -->|tenant-scoped heartbeat + policy pull| CP
  Apps --> CNI --> EdgePool
  EdgePool --> PE
  EdgePool --> Store
  EdgePool --> Obs
  Mesh --> Store
  Mesh --> Obs
```

**Control plane** owns tenants, users, API tokens, policy lifecycle, feature flags, audit streams, and integration endpoints (webhooks, SIEM). **Data plane** runs inspection: hosted **`spectral-edge`** for HTTP traffic you terminate in the service, and optional **`spectral-mesh`** agents installed on customer Linux hosts (same policy engine as today—see **[`POLICY_MESH_AND_EDGE.md`](POLICY_MESH_AND_EDGE.md)**).

## Tenant isolation models

You can mix models by tier; document the security and cost tradeoff for each.

| Model | Description | When it fits |
|-------|-------------|----------------|
| **A — Dedicated edge** | One or more `spectral-edge` instances **per tenant** (namespace, VPC, or cluster). | Strong isolation, regulated customers, predictable noisy-neighbor behavior. |
| **B — Shared edge, hard isolation** | Shared binaries but **separate listeners or routes**, **network policies**, **per-tenant secrets**, and **strict CPU/memory quotas**. | Default for mid-market; requires careful routing and secrets handling. |
| **C — Mesh-only SaaS** | No hosted edge; you only operate **control plane + ingestion** for **`spectral-mesh`** agents and alerts. | Fastest path if customers already have their own ingress inspection. |

**Mesh agents** are usually **per customer fleet** (many hosts), with a **tenant id** and **workload identity** baked into enrollment—not shared across tenants.

## Control plane (to build)

Responsibilities:

- **Identity:** Tenant creation, **OIDC/SSO** for admins, **API keys** or **OAuth client credentials** for automation.
- **Authorization:** Roles (e.g. viewer vs policy editor vs billing admin) and **scoped tokens** for agents and CI.
- **Policy service:** Stores **versioned** policy documents compatible with **`internal/policy`** (same JSON schema as OSS). Supports rollout, rollback, and “draft vs active” per environment (e.g. staging vs prod).
- **Enrollment:** Issues **short-lived** or **rotatable** credentials for `spectral-mesh` and for routing to hosted edge (if applicable).
- **Audit:** Append-only log of configuration changes, policy publishes, and admin actions.
- **Integrations:** Webhooks for `policy_alert`-shaped events, SIEM export, Slack—not only stdout in customer clusters.

The OSS binaries remain **policy consumers**; the SaaS adds **authoritative storage and delivery** for those policies.

## Data plane (this repo + hosting)

| Component | Role in SaaS |
|-----------|----------------|
| **`spectral-edge`** | Natural **hosted** inspection tier for API traffic steered to your endpoints; scale horizontally behind a load balancer. Operational patterns in **[`EDGE_PRODUCTION.md`](EDGE_PRODUCTION.md)** apply; SaaS adds **per-tenant routing** and **quotas**. |
| **`spectral-mesh`** | **Customer-installed** agent on Linux; reports to your control plane for policy updates and optionally ships alerts to your API. Requires clear **agent identity** and **upgrade** story. |
| **Policy engine** | Shared **`internal/policyengine`** semantics so mesh and edge stay aligned (already the direction of **[`POLICY_MESH_AND_EDGE.md`](POLICY_MESH_AND_EDGE.md)**). |

## Metering and billing events

Define **billable units** early and emit structured events to a pipeline (Kafka, Pub/Sub, or equivalent) for aggregation into Stripe usage meters, Metronome, or internal billing.

Example **event shape** (illustrative):

```json
{
  "event_id": "01JQ...",
  "tenant_id": "tnt_...",
  "event_type": "edge.request.scanned",
  "occurred_at": "2026-04-03T12:00:00Z",
  "quantity": 1,
  "dimensions": {
    "region": "us-east-1",
    "bytes_in": 4096,
    "policy_version": "pv_12"
  }
}
```

**Candidate dimensions** to track (choose what you will actually price):

- Requests scanned (edge), bytes buffered, policy evaluations.
- Alerts emitted (`policy_alert` count), deduplicated vs raw.
- Active agents (mesh) or active endpoints (edge).
- Optional: API calls to control plane (for seat-based or ops-heavy tiers).

## Alert and log pipeline

Today, **`policy_alert`** JSON goes to **stdout** and metrics to **Prometheus**. In SaaS you typically:

1. **Ingest** structured logs into your store with **tenant_id** on every record (inject via sidecar, agent wrapper, or edge config—not by trusting client-supplied headers alone).
2. **Retain** per tier and jurisdiction; support **export** and **deletion** requests.
3. **Separate** “platform telemetry” (your SRE metrics) from “customer content-derived signals” for access control and compliance narratives.

Redaction and preview behavior remain governed by existing flags and **[`EDGE_THREAT_MODEL.md`](EDGE_THREAT_MODEL.md)**; SaaS must not weaken those defaults for lower tiers without explicit consent.

## Compliance and residency

Decisions to lock before enterprise sales:

- **Regions:** Where edge and storage run; whether **mesh** data can leave a customer’s country.
- **Encryption:** TLS everywhere; **encryption at rest** for policy and alert stores; optional **customer-managed keys** for upmarket tiers.
- **Process:** SOC 2 roadmap, DPA, subprocessors list, vulnerability disclosure (**SECURITY.md**-style), and support SLAs—see **[`ENTERPRISE_SUPPORT.md`](ENTERPRISE_SUPPORT.md)** for commercial framing (not legal advice).

## Reliability and fairness

- **Per-tenant quotas:** HTTP concurrency, **`-max-body`**, requests per second (aligns with **`-http-ratelimit-rps`** concept on edge), and alert rate caps—enforced in the data path and surfaced in the console before customers hit hard failures.
- **SLOs:** Separate **control plane** availability (console, policy API) from **data plane** (inspection). Publish a **status page** and error budgets.
- **Blast radius:** Prefer **cell-based** or **shard-based** edge pools so one bad tenant or bad deploy does not drain the whole fleet.

## Phased evolution

| Phase | Focus |
|-------|--------|
| **1** | Tenant model + auth + audit + policy API; single-region hosted edge (model A or B). |
| **2** | Metering, billing integration, webhooks, retention policies. |
| **3** | Mesh enrollment at scale, multi-region, stronger isolation (dedicated pools, CMK). |

## Related documents

- **[`POLICY_MESH_AND_EDGE.md`](POLICY_MESH_AND_EDGE.md)** — Shared policy JSON between mesh and edge.
- **[`EDGE_PRODUCTION.md`](EDGE_PRODUCTION.md)** — Edge hardening patterns (auth, trusted proxies, rate limits).
- **[`EDGE_THREAT_MODEL.md`](EDGE_THREAT_MODEL.md)** — Trust boundaries for hosted edge.
- **[`EDGE_VS_MESH.md`](EDGE_VS_MESH.md)** — When to use which component.
- **[`ENTERPRISE_SUPPORT.md`](ENTERPRISE_SUPPORT.md)** — Support and commercial packaging (not a substitute for compliance counsel).
