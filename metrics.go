package main

import (
	"github.com/cilium/ebpf"
	"github.com/prometheus/client_golang/prometheus"

	"spectral-mesh/internal/policy"
)

type metrics struct {
	ringbufEvents               prometheus.Counter
	policyAlerts                prometheus.Counter
	policyAlertsRateLimited     prometheus.Counter
	ringbufReadErrs             prometheus.Counter
	uprobeHooksOK               prometheus.Counter
	uprobeAttachFailOpen        prometheus.Counter
	uprobeAttachFailUprobe      prometheus.Counter
	rollPrunedPIDs              prometheus.Counter
	policyReloads               prometheus.Counter
	policyReloadErrors          prometheus.Counter
	policyDedupeSuppressed      prometheus.Counter
	policyBlockMatchObserveOnly prometheus.Counter
	bpfBlockingEnabled          prometheus.Gauge
	policyBlockRulesConfigured  prometheus.Gauge
}

func registerMetrics(reg prometheus.Registerer, ringbufDrops, tlsBlockedWrites *ebpf.Map) *metrics {
	m := &metrics{
		ringbufEvents: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "spectral_mesh_ringbuf_events_total",
			Help: "TLS plaintext chunks read from the BPF ring buffer.",
		}),
		policyAlerts: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "spectral_mesh_policy_alerts_total",
			Help: "Policy matches emitted to logs (after rate limiting).",
		}),
		policyAlertsRateLimited: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "spectral_mesh_policy_alerts_rate_limited_total",
			Help: "Policy matches suppressed by alert rate limiting.",
		}),
		ringbufReadErrs: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "spectral_mesh_ringbuf_read_errors_total",
			Help: "Userspace ringbuf Read errors (excluding normal close).",
		}),
		uprobeHooksOK: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "spectral_mesh_uprobe_attach_success_total",
			Help: "Successful SSL_write uprobe attachments to a libssl path.",
		}),
		uprobeAttachFailOpen: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "spectral_mesh_uprobe_attach_open_errors_total",
			Help: "Failures opening a mapped libssl path for uprobe (OpenExecutable).",
		}),
		uprobeAttachFailUprobe: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "spectral_mesh_uprobe_attach_probe_errors_total",
			Help: "Failures attaching SSL_write uprobe after the library was opened.",
		}),
		rollPrunedPIDs: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "spectral_mesh_roll_buffer_pids_pruned_total",
			Help: "PIDs removed from rolling plaintext state after process exit.",
		}),
		policyReloads: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "spectral_mesh_policy_reloads_total",
			Help: "Successful policy reloads (e.g. SIGHUP).",
		}),
		policyReloadErrors: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "spectral_mesh_policy_reload_errors_total",
			Help: "Failed policy reload attempts.",
		}),
		policyDedupeSuppressed: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "spectral_mesh_policy_alert_dedupe_suppressed_total",
			Help: "Policy matches suppressed by alert deduplication window.",
		}),
		policyBlockMatchObserveOnly: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "spectral_mesh_policy_block_match_observe_only_total",
			Help: "Matches on a block rule while -enable-bpf-blocking is off (userspace observe only; kernel did not wipe).",
		}),
		bpfBlockingEnabled: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "spectral_mesh_bpf_blocking_enabled",
			Help: "1 if -enable-bpf-blocking is on; 0 otherwise.",
		}),
		policyBlockRulesConfigured: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "spectral_mesh_policy_block_rules_configured",
			Help: "Number of block rules synced toward the BPF limit (max 8).",
		}),
	}

	reg.MustRegister(
		m.ringbufEvents,
		m.policyAlerts,
		m.policyAlertsRateLimited,
		m.ringbufReadErrs,
		m.uprobeHooksOK,
		m.uprobeAttachFailOpen,
		m.uprobeAttachFailUprobe,
		m.rollPrunedPIDs,
		m.policyReloads,
		m.policyReloadErrors,
		m.policyDedupeSuppressed,
		m.policyBlockMatchObserveOnly,
		m.bpfBlockingEnabled,
		m.policyBlockRulesConfigured,
		prometheus.NewGaugeFunc(prometheus.GaugeOpts{
			Name: "spectral_mesh_ringbuf_reserve_drops_total",
			Help: "Cumulative bpf_ringbuf_reserve failures in the kernel (sum of per-CPU counters).",
		}, func() float64 {
			sum, err := sumPerCPUU64(ringbufDrops)
			if err != nil {
				return 0
			}
			return float64(sum)
		}),
		prometheus.NewGaugeFunc(prometheus.GaugeOpts{
			Name: "spectral_mesh_tls_blocked_writes_kernel_total",
			Help: "Cumulative TLS writes wiped in-kernel due to block policy (sum of per-CPU counters).",
		}, func() float64 {
			sum, err := sumPerCPUU64(tlsBlockedWrites)
			if err != nil {
				return 0
			}
			return float64(sum)
		}),
	)
	return m
}

func (m *metrics) setPolicyMetrics(doc *policy.Document, bpfBlocking bool) {
	if doc == nil {
		return
	}
	n := len(policy.BlockRulesForBPF(doc, policy.MaxBlockPatternsInBPF))
	m.policyBlockRulesConfigured.Set(float64(n))
	if bpfBlocking {
		m.bpfBlockingEnabled.Set(1)
	} else {
		m.bpfBlockingEnabled.Set(0)
	}
}

func sumPerCPUU64(m *ebpf.Map) (uint64, error) {
	key := uint32(0)
	vals := make([]uint64, ebpf.MustPossibleCPU())
	if err := m.Lookup(key, vals); err != nil {
		return 0, err
	}
	var sum uint64
	for _, v := range vals {
		sum += v
	}
	return sum, nil
}
