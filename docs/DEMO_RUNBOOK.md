# Sales demo runbook

Use this to run a **repeatable live demo** of Spectral Mesh: what to say, what to show, and what to do if something breaks. It favors **`spectral-edge`** first (no Linux VM, no eBPF) so you can demo from a laptop.

## What you are selling (one sentence)

**Policy-driven detection of sensitive content in AI- and API-style traffic**—same rule format at the **HTTP edge** (`spectral-edge`) or **on the host** next to workloads (`spectral-mesh`, Linux/eBPF)—with structured **`policy_alert`** logs and Prometheus metrics.

## Know your audience

| Audience | Lead with | De-emphasize |
|----------|-------------|----------------|
| **Security / GRC** | Data flow, audit logs, optional threat model doc, “observe vs block” | BPF verifier details |
| **Platform / SRE** | Deployment options (sidecar, DaemonSet, VM), metrics, health probes, runbooks | Kernel internals |
| **Engineering** | Shared policy JSON, Aho–Corasick path, `spectral-edge` vs `spectral-mesh` table | — |

Keep **[`EDGE_VS_MESH.md`](EDGE_VS_MESH.md)** and **[`EDGE_THREAT_MODEL.md`](EDGE_THREAT_MODEL.md)** open in tabs for deep questions.

## Time-boxed narratives

### ~30 seconds (elevator)

“We inspect API-style traffic with the **same policy file** you’d use for DLP-style rules. At the **edge**, it’s an HTTP service after your load balancer. **On the host**, it’s a Linux sensor next to apps using OpenSSL. Both emit **JSON alerts** and **Prometheus metrics**—so you can operationalize it like anything else in your stack.”

### ~2 minutes (problem → solution)

1. **Problem:** LLM and API gateways move sensitive strings in **HTTP bodies**; traditional network tools often don’t see **TLS plaintext**, and app teams don’t want invasive agents.
2. **Approach A — edge:** Terminate TLS at your **ingress**, route HTTP through **`spectral-edge`**, scan bodies, optional forward to the provider.
3. **Approach B — host:** On **Linux**, **`spectral-mesh`** attaches where **OpenSSL** writes TLS plaintext—broad coverage without changing app code.
4. **Proof:** Show a **`policy_alert`** line and a Grafana or Prometheus counter moving.

### ~5 minutes (live)

Follow **Track A** below, then optionally open Grafana (**Track B**). Reserve **Track C** for technical buyers with a Linux VM ready.

---

## Prerequisites (before the call)

- [ ] Repo cloned; **`make edge`** works (`CGO_ENABLED=0`).
- [ ] Terminal font large enough to read JSON logs when shared.
- [ ] (Optional) Docker running for **Track B** (`monitoring/docker compose`).
- [ ] (Optional) Linux VM or bare metal for **Track C** with `spectral-mesh` built (`make` after `make generate`).

**Backup:** If live demo fails, show a **pre-captured** `policy_alert` JSON line and a **screenshot** of the Grafana “Spectral edge” dashboard—still credible.

---

## Track A — spectral-edge (recommended default)

**Story:** “This is the edge inspector: same policy as the host sensor, pure userspace, runs anywhere.”

### Steps

1. **Terminal 1 — start the edge**

   ```bash
   cd /path/to/spectral-mesh
   make edge
   ./spectral-edge -listen 127.0.0.1:8080
   ```

   **Say:** Built-in policy includes sample strings (e.g. **Project Ethos**); we can swap in your **`policy.json`** with **` -policy`**.

2. **Terminal 2 — drive traffic**

   ```bash
   ./scripts/simulate_edge.sh
   ```

   Or a single request:

   ```bash
   curl -sS -X POST http://127.0.0.1:8080/v1/chat/completions \
     -H "Content-Type: application/json" \
     -d '{"messages":[{"role":"user","content":"Project Ethos executive briefing"}]}' -o /dev/null -w "HTTP %{http_code}\n"
   ```

3. **Show the win — `policy_alert` on Terminal 1**

   Point at: **`sensor_kind":"edge"`**, **`rule_id`**, **`redacted_preview`** (masked), optional **`client_ip`**, **`request_path`**.

   **Say:** “This is what ships to your SIEM or log store—structured, grep-friendly, same shape as the host sensor for correlation.”

4. **Optional — scan-only API (no proxy)**

   ```bash
   curl -sS -X POST http://127.0.0.1:8080/v1/scan -d 'test Project Ethos'
   ```

   **Say:** “`/v1/scan` returns match metadata for integrations; full **`policy_alert`** logging is on the proxied path or configurable per deployment.”

5. **Upstream (only if asked)**

   Do **not** demo **`-upstream`** to a fake `example.com` host (DNS fails). Per **[`EDGE.md`](EDGE.md)**, use a **real** base URL or **httpbin** + **`PATH_SUFFIX=/post`** if you need a green end-to-end proxy demo.

### If something breaks (Track A)

| Symptom | Fix |
|---------|-----|
| `bind: address already in use` | Change **`-listen 127.0.0.1:9099`** and set **`EDGE_URL=http://127.0.0.1:9099`** for the script. |
| No `policy_alert` | Body must contain a **built-in pattern** (e.g. **Project Ethos**) or use **`-policy`** with your rule. |
| `connection refused` | Edge not running or wrong port. |

---

## Track B — Grafana (optional, ~3 minutes)

**Story:** “This is how your NOC or platform team watches it.”

1. **Terminal — edge** (same as Track A, keep it running).

2. **From `monitoring/`**

   ```bash
   cd monitoring && docker compose up -d
   ```

3. **Browser:** Grafana **http://127.0.0.1:3000** (default `admin` / `admin`) → folder **Spectral Mesh** → dashboard **Spectral edge**.

4. **Generate load** — rerun **`./scripts/simulate_edge.sh`** or **`./scripts/load_edge_smoke.sh`** (from repo root).

5. **Say:** Point at **throughput**, **policy alerts/s**, **latency p95**, and the **optional features** row if you discussed gzip / request IDs / response scan.

**Prometheus:** **http://127.0.0.1:9091/targets** — show **spectral-edge** **UP**.

---

## Track C — spectral-mesh (Linux only)

**Story:** “Same policy engine; here we sit next to the TLS stack on the host—no HTTP proxy required for outbound calls.”

1. **Linux**, after **`make`** (includes **`go generate`**):

   ```bash
   sudo ./spectral-mesh -metrics-addr :9090
   ```

2. **Second terminal**

   ```bash
   ./scripts/simulate_mesh.sh
   ```

   Or **`./scripts/flood_https.sh`** for volume (see root **[`README.md`](../README.md)**).

3. **Show:** `policy_alert` with **`sensor_kind`** not edge, **`comm`**, **`pid`**, BPF-related fields; **`spectral_mesh_*`** metrics if Grafana **Spectral mesh** dashboard is up.

**Say:** “Coverage is ‘processes using dynamic **libssl** on this node’—different visibility model than the edge; many teams use **both**.”

**If uprobes don’t attach:** Fall back to Track A only; don’t debug BPF on a sales call—use **[`docs/RUNBOOK.md`](RUNBOOK.md)** later.

---

## Objection handling (short answers)

| Objection | Response |
|-----------|----------|
| “We already have a CASB / SWG.” | We’re **complementary**: policy you control, **substring** alerts, optional **host-side** visibility for TLS **without** decrypting at a central appliance. |
| “Will this block production traffic?” | Default is **observe**; **edge** can **403** on block rules; **mesh** optional BPF wipe is **off by default**—see **[`PACKAGING.md`](PACKAGING.md)**. |
| “Is my data sent to you?” | **No cloud dependency** in the open-source path; logs are **your** stdout / metrics endpoint. See **[`DATA_HANDLING.md`](DATA_HANDLING.md)**. |
| “macOS?” | **`spectral-edge`** yes; **`spectral-mesh`** requires **Linux** at runtime. |

---

## Closing the meeting

1. **Recap:** One policy format → edge and/or host → JSON + Prometheus.
2. **Leave-behind:** Point to **[`README.md`](../README.md)**, **[`docs/EDGE.md`](EDGE.md)**, **[`EDGE_THREAT_MODEL.md`](EDGE_THREAT_MODEL.md)**.
3. **Next step:** Technical POC (their **`policy.json`**, their staging ingress), or security review packet (threat model + data handling).

---

## Appendix — demo checklist (printable)

- [ ] Track A rehearsed once
- [ ] Port **8080** free (or alternate port + env scripted)
- [ ] Optional: Grafana up, **Spectral edge** dashboard loads
- [ ] Optional: Linux VM ready for Track C
- [ ] Backup: one screenshot + one log line saved offline
