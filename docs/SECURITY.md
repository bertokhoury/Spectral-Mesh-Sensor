# Security

## Supported versions

Security fixes are intended for the **latest tagged release** and the **default branch** (`main`). Older tags may not receive backports unless a **commercial support** agreement explicitly says otherwise ([`ENTERPRISE_SUPPORT.md`](ENTERPRISE_SUPPORT.md)).

| Artifact | Notes |
|----------|--------|
| **`spectral-edge` binaries & SBOM** | Published on **GitHub Releases** when you push a **`v*`** tag ([`.github/workflows/release-edge.yml`](../.github/workflows/release-edge.yml)). Includes **`checksums.txt`** and a **CycloneDX JSON** SBOM of **Go module dependencies** (`spectral-edge-*-sbom.cdx.json`). |
| **`spectral-edge` container** | **GHCR** image tagged with the release version (`ghcr.io/<owner>/<repo>/spectral-edge:<tag>`). Scan the image with your org’s container scanner; SBOM above covers Go deps in the binary. |
| **`spectral-mesh`** | Build from source / your pipeline; generate SBOM with `cyclonedx-gomod` or `syft` locally if required (see below). |

## SBOM (software bill of materials)

- **Releases:** GitHub Release assets include **`spectral-edge-<version>-sbom.cdx.json`** (CycloneDX, Go module dependencies) generated at release time.
- **Local:** From the repo root, with Go installed:  
  `go install github.com/CycloneDX/cyclonedx-gomod/cmd/cyclonedx-gomod@latest`  
  `cyclonedx-gomod mod -json -output sbom.cdx.json .`  
  Or use **[Syft](https://github.com/anchore/syft)** / your CI to scan images or binaries.

## Verifying release integrity

- **`checksums.txt`** on each GitHub Release lists **SHA-256** hashes of the **`spectral-edge_*.tar.gz`** artifacts—verify before deploy.
- **Optional signing:** For **cosign / sigstore** or **GPG** signing of tarballs or images, use your org’s signing keys and CI secrets—document the verification command for customers ([`ENTERPRISE_SELF_HOSTED.md`](ENTERPRISE_SELF_HOSTED.md)).

## Reporting a vulnerability

Please **do not** open a public GitHub issue for **unfixed** security vulnerabilities in this software.

**Preferred:** Use **[GitHub private vulnerability reporting](https://docs.github.com/en/code-security/security-advisories/guidance-on-reporting-and-writing-information-about-vulnerabilities/privately-reporting-a-security-vulnerability)** for this repository if enabled by the maintainer (Settings → Security → Code security).

**Email:** If private reporting is not enabled, contact maintainers at a **non-public** address (replace with your organization’s security contact):

- **security@example.com** (placeholder — replace before production use)

Include:

- Short description of the issue and impact  
- Steps to reproduce (if possible)  
- Affected versions or commit hashes  

You should receive an acknowledgment within a **few business days** for a valid report. Severity and capacity determine how quickly a fix can land.

## Disclosure

We ask that you allow a reasonable window (for example **90 days**) before public disclosure after a fix is available, unless a shorter period is required by law.

## Scope notes

This tool inspects **TLS plaintext in user space** via uprobes on `SSL_write`. Deploy only where **policy, employment law, and contracts** allow such monitoring. This document covers **software defects**, not legal authorization to monitor endpoints.

When **kernel-side blocking** is enabled (`-enable-bpf-blocking` with `action: block` rules), the eBPF program may **overwrite bytes in the target process’s outbound buffer**. Treat as a **high-privilege** feature; review [`EDGE_THREAT_MODEL.md`](EDGE_THREAT_MODEL.md) and [`DATA_HANDLING.md`](DATA_HANDLING.md). Logs and metrics do not stream full plaintext by default.

---

See also **[`INFOSEC_SUMMARY.md`](INFOSEC_SUMMARY.md)** for a one-page overview for reviewers.
