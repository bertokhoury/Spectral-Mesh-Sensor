# Enterprise support (playbook)

This document is a **practical template** for offering recurring **support and maintenance** around Spectral Mesh—not legal advice. Run pricing, contracts, and liability language past counsel before you sell.

## What you are selling

Customers pay annually (or monthly) for **predictable access to expertise** and **predictable handling of incidents**, not for a different binary. Typical deliverables:

| Deliverable | Why it recurs |
|-------------|----------------|
| Named support channel (email/ticketing portal) | Ongoing operational need |
| Response-time targets (best-effort vs. business-hours vs. 24×7) | Risk reduction for the buyer |
| Security advisory notifications & upgrade guidance | Kernel/BPF/OpenSSL ecosystem moves |
| Help with deployment (Kubernetes, capabilities, host visibility) | Every environment is different |
| Bug triage and prioritization on supported versions | They need a path when something breaks |

Optional add-ons that stay “support-shaped” (not a separate product): **onboarding workshops**, **architecture review**, **custom policy tuning** (billed as time-boxed SOW once, then maintenance on the support contract).

## Suggested tiers (example—rename and reprice)

| | **Community** | **Standard** | **Premium** |
|---|----------------|--------------|-------------|
| **Price anchor** | Free | \$X / node / year or flat \$Y / org | \$Z (higher floor) |
| **Channels** | Public issues only | Private ticket + email | + Slack/Teams channel optional |
| **Hours** | — | Business hours, single region | 24×7 or follow-the-sun if you staff it |
| **Response** | Best effort | e.g. next business day P1 | e.g. P1 in N hours |
| **Releases** | Latest from repo | **Supported release** tags + release notes | + **security backports** to last N minor (only if you commit) |
| **Scope** | — | Install, upgrade, metrics, policy file, known limitations | + escalation path for kernel/OpenSSL matrix |

**Rule of thumb:** Do not promise outcomes you cannot staff (e.g. 24×7 with one person). Under-promise on SLAs until you have paging and coverage.

## In scope vs. out of scope (example)

**In scope (support):**

- Installation and upgrade on documented OS/Kubernetes patterns  
- Interpreting metrics (drops, attach failures, alert rates)  
- Policy JSON format and tuning guidance  
- Clarifying documented behavior and limitations  

**Out of scope (unless separate SOW):**

- Custom feature development  
- Legal/compliance sign-off for monitoring in their jurisdiction  
- Guarantees about detecting every TLS stack (non–OpenSSL, static linking, etc.)  
- Incident response inside their network beyond advising on this software  

Publish this boundary in your order form or support appendix to reduce scope creep.

## Operations you need before selling

1. **Private ticketing** — Even a dedicated email + shared inbox is enough to start; later move to Zendesk/Jira Service Management/etc.  
2. **Versioning** — Tag releases (`v0.x.y`), changelog, and state which tags are “supported.”  
3. **Security process** — Use [`docs/SECURITY.md`](SECURITY.md): replace the placeholder disclosure email and set triage SLAs (you can start with “best effort, 5 business days”). Enable **[private vulnerability reporting](https://docs.github.com/en/code-security/security-advisories/guidance-on-reporting-and-writing-information-about-vulnerabilities/privately-reporting-a-security-vulnerability)** on the GitHub repo if possible.  
4. **SBOMs** — GitHub Releases for **`spectral-edge`** include a **CycloneDX** JSON dependency SBOM (`*-sbom.cdx.json`); document in customer questionnaires ([`SECURITY.md`](SECURITY.md)).  
5. **Signed artifacts (when revenue justifies it)** — Cosign/sigstore or checksums + provenance; enterprises often ask in security questionnaires ([`ENTERPRISE_SELF_HOSTED.md`](ENTERPRISE_SELF_HOSTED.md)).  
6. **Commercial paperwork** — MSA + order form (or DPA if you touch customer data in support tickets—usually minimal, but get advice).

## Pricing mechanics that work

- **Per node / per CPU / per cluster** aligns with how infra is bought; **flat annual** is simpler early.  
- **Floor price** so small deals do not consume unlimited time.  
- **Pilot → annual** with a clear success criterion (e.g. stable metrics for 30 days on N nodes).

## First commercial milestones

1. One **design partner** at a discount for a **case study** (logo + quote).  
2. Documented **support runbook** (install, upgrade, common failures).  
3. Repeatable **release checklist** (tests, image publish, notes).

---

This playbook is meant to align the **enterprise support lane** with what the codebase actually is today: a host-level sensor with clear limits. Expand the doc as you add LTS branches, signing, or paid-only channels.
