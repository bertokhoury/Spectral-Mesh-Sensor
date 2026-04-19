# OpenShift deployment (spectral-mesh)

These steps deploy the **host sensor** (`spectral-mesh`) as a **privileged** workload so it can load eBPF and read host `/proc`. **`spectral-edge`** is not part of this manifest; run it as a separate Deployment, sidecar, or route traffic through your ingress—see **[`docs/EDGE.md`](../docs/EDGE.md)**, **[`Dockerfile.edge`](../Dockerfile.edge)** (distroless image), and **[`.github/workflows/release-edge.yml`](../.github/workflows/release-edge.yml)** (prebuilt **GHCR** images on **`v*`** tags).

Container images: the repo root **[`Dockerfile`](../Dockerfile)** builds **spectral-mesh** (UBI, eBPF toolchain in build stage). **`Dockerfile.edge`** is a separate, minimal image for **spectral-edge** only.

## Prerequisites

Run as a user with **`cluster-admin`** (or equivalent) to create namespaces, SCC bindings, and DaemonSets.

## Steps

1. **Create the namespace**

   ```bash
   oc create namespace spectral-mesh-system
   ```

2. **Create a service account** used by the DaemonSet

   ```bash
   oc create sa spectral-mesh-sa -n spectral-mesh-system
   ```

3. **Grant privileged SCC** to the service account (required for host PID, BPF, and `/proc` access in typical setups)

   ```bash
   oc adm policy add-scc-to-user privileged -z spectral-mesh-sa -n spectral-mesh-system
   ```

4. **Apply the DaemonSet**

   [`daemonset.yml`](daemonset.yml) sets **`serviceAccountName: spectral-mesh-sa`**, **`hostPID: true`**, metrics on port **9090**, and resource requests/limits. Adjust the **container image** to your registry and add a **ConfigMap** volume for **`-policy`** if you externalize policy JSON.

   ```bash
   oc apply -f daemonset.yml
   ```

Review image names, resource limits, and network policies for your environment before production use.

## spectral-edge on OpenShift (separate workload)

Deploy **`spectral-edge`** like any non-privileged HTTP service: no SCC beyond what your namespace allows, no host PID. Point **`Deployment.spec.template.spec.containers[].image`** at **`ghcr.io/<org>/<repo>/spectral-edge:<tag>`** (from a **`v*`** release) or build **[`Dockerfile.edge`](../Dockerfile.edge)** into your registry. Expose metrics via **`Service`** / **`ServiceMonitor`** (scraping **`-listen`** or **`-metrics-listen`** as you configure).
