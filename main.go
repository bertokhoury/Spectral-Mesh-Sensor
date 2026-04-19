package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/cilium/ebpf/link"
	"github.com/cilium/ebpf/ringbuf"
	"github.com/cilium/ebpf/rlimit"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"spectral-mesh/internal/allowlist"
	"spectral-mesh/internal/dedupe"
	"spectral-mesh/internal/policy"
	"spectral-mesh/internal/policyengine"
	"spectral-mesh/internal/rollbuf"
)

//go:generate go run github.com/cilium/ebpf/cmd/bpf2go -no-strip -target amd64 -go-package main -type event Spectral bpf/scrubber.c -- -I./bpf -O2 -fno-unroll-loops
//go:generate go run github.com/cilium/ebpf/cmd/bpf2go -no-strip -target arm64 -go-package main -type event Spectral bpf/scrubber.c -- -I./bpf -O2 -fno-unroll-loops

func procRootFromEnv() string {
	p := strings.TrimSpace(os.Getenv("HOST_PROC"))
	if p == "" {
		return "/proc"
	}
	return strings.TrimSuffix(p, "/")
}

func envOrDefault(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func parseLogLevel(s string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

// discoverAndAttach scans procRoot for processes mapping OpenSSL and attaches uprobes once per library inode.
func discoverAndAttach(logger *slog.Logger, procRoot string, objs *SpectralObjects, attachedCache map[string]bool, m *metrics) {
	files, err := os.ReadDir(procRoot)
	if err != nil {
		logger.Warn("discover_read_proc_failed", "proc_root", procRoot, "error", err.Error())
		return
	}

	for _, f := range files {
		if !f.IsDir() || len(f.Name()) == 0 || f.Name()[0] < '0' || f.Name()[0] > '9' {
			continue
		}

		mapsPath := fmt.Sprintf("%s/%s/maps", procRoot, f.Name())
		file, err := os.Open(mapsPath)
		if err != nil {
			continue
		}

		scanner := bufio.NewScanner(file)
		for scanner.Scan() {
			line := scanner.Text()
			if !strings.Contains(line, "libssl.so") {
				continue
			}
			parts := strings.Fields(line)
			if len(parts) < 6 {
				continue
			}

			hostLibPath := fmt.Sprintf("%s/%s/root%s", procRoot, f.Name(), parts[5])

			if attachedCache[hostLibPath] {
				continue
			}

			executable, err := link.OpenExecutable(hostLibPath)
			if err != nil {
				m.uprobeAttachFailOpen.Inc()
				logger.Debug("uprobe_open_failed", "libssl_path", hostLibPath, "error", err.Error())
				continue
			}

			_, err = executable.Uprobe("SSL_write", objs.ProbeSslWrite, nil)
			if err != nil {
				m.uprobeAttachFailUprobe.Inc()
				logger.Debug("uprobe_attach_failed", "libssl_path", hostLibPath, "error", err.Error())
				continue
			}

			logger.Info("uprobe_attached", "libssl_path", hostLibPath, "seen_via_pid", f.Name())
			attachedCache[hostLibPath] = true
			m.uprobeHooksOK.Inc()
		}
		if err := scanner.Err(); err != nil {
			logger.Debug("maps_scan_error", "path", mapsPath, "error", err.Error())
		}
		file.Close()
	}
}

func main() {
	policyPath := flag.String("policy", "", "path to policy JSON (v2 rules or legacy patterns); omit for built-in defaults")
	metricsAddr := flag.String("metrics-addr", "", "HTTP listen address for metrics and health (e.g. :9090); empty disables")
	logLevel := flag.String("log-level", envOrDefault("LOG_LEVEL", "info"), "log level: debug, info, warn, error")
	ringbufBytes := flag.Uint("ringbuf-bytes", 0, "BPF ring buffer size in bytes (power of 2, multiple of page size; 0=16MiB)")
	logRedactedPreview := flag.Bool("log-redacted-preview", true, "include redacted_preview field on policy_alert logs")
	alertMaxGlobal := flag.Int("alert-max-per-window", 0, "max policy alerts per window across all PIDs (0=unlimited)")
	alertMaxPerPID := flag.Int("alert-max-per-pid-per-window", 0, "max policy alerts per PID per window (0=unlimited)")
	alertWindow := flag.Duration("alert-window", time.Minute, "window for alert rate limits")
	alertDedupeWindow := flag.Duration("alert-dedupe-window", 0, "suppress duplicate alerts for the same PID+rule within this window (0=off)")
	allowlistPath := flag.String("allowlist", "", "optional JSON allowlist ({\"comm_prefixes\":[\"...\"]}) to skip alerts")
	enableBpfBlocking := flag.Bool("enable-bpf-blocking", false, "load block rules into the kernel (may wipe outbound TLS plaintext on match); off by default")
	logPayloadSHA256 := flag.Bool("log-payload-sha256", false, "include SHA-256 of rolling plaintext buffer on policy_alert")
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Printf("%s commit=%s built=%s\n", Version, GitCommit, BuildTime)
		os.Exit(0)
	}

	logHandler := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: parseLogLevel(*logLevel)})
	logger := slog.New(logHandler)

	doc, err := policy.LoadDocument(*policyPath)
	if err != nil {
		logger.Error("policy_load_failed", "error", err.Error())
		os.Exit(1)
	}

	eng0, err := policyengine.New(doc)
	if err != nil {
		logger.Error("policy_build_failed", "error", err.Error())
		os.Exit(1)
	}
	polHolder := policyengine.NewHolder(eng0)
	limiter := newAlertLimiter(*alertWindow, *alertMaxGlobal, *alertMaxPerPID)
	alertDeduper := dedupe.NewWindow(*alertDedupeWindow, 100_000)

	al, err := allowlist.Load(*allowlistPath)
	if err != nil {
		logger.Error("allowlist_load_failed", "error", err.Error())
		os.Exit(1)
	}

	if err := rlimit.RemoveMemlock(); err != nil {
		logger.Error("rlimit_memlock", "error", err.Error())
		os.Exit(1)
	}

	objs, err := loadSpectralBPF(uint32(*ringbufBytes))
	if err != nil {
		logger.Error("bpf_load_failed", "error", err.Error())
		os.Exit(1)
	}
	defer objs.Close()

	if err := syncBlockBPF(objs, *enableBpfBlocking, doc); err != nil {
		logger.Error("bpf_block_sync_failed", "error", err.Error())
		os.Exit(1)
	}

	reg := prometheus.NewRegistry()
	m := registerMetrics(reg, objs.RingbufDrops, objs.TlsBlockedWrites)
	m.setPolicyMetrics(doc, *enableBpfBlocking)

	var (
		srv       *http.Server
		ready     atomic.Bool
		metricsLn string
	)
	if addr := strings.TrimSpace(*metricsAddr); addr != "" {
		metricsLn = addr
		mux := http.NewServeMux()
		mux.Handle("/metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{
			Registry:          reg,
			EnableOpenMetrics: true,
		}))
		mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ok\n"))
		})
		mux.HandleFunc("/readyz", func(w http.ResponseWriter, _ *http.Request) {
			if ready.Load() {
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte("ok\n"))
				return
			}
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("starting\n"))
		})
		mux.HandleFunc("/version", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]string{
				"version":    Version,
				"git_commit": GitCommit,
				"build_time": BuildTime,
			})
		})
		srv = &http.Server{Addr: addr, Handler: mux}
		go func() {
			logger.Info("metrics_listen", "addr", addr)
			if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				logger.Error("metrics_server", "error", err.Error())
			}
		}()
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// SIGHUP reloads policy from -policy file only.
	sigHUP := make(chan os.Signal, 2)
	signal.Notify(sigHUP, syscall.SIGHUP)
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-sigHUP:
				if strings.TrimSpace(*policyPath) == "" {
					logger.Warn("policy_reload_ignored", "reason", "set_-policy_to_a_file_to_enable_SIGHUP_reload")
					continue
				}
				doc2, err := policy.LoadDocument(*policyPath)
				if err != nil {
					m.policyReloadErrors.Inc()
					logger.Error("policy_reload_failed", "error", err.Error())
					continue
				}
				st, err := policyengine.New(doc2)
				if err != nil {
					m.policyReloadErrors.Inc()
					logger.Error("policy_reload_build_failed", "error", err.Error())
					continue
				}
				if err := syncBlockBPF(objs, *enableBpfBlocking, doc2); err != nil {
					m.policyReloadErrors.Inc()
					logger.Error("policy_reload_bpf_block_sync_failed", "error", err.Error())
					continue
				}
				polHolder.Store(st)
				m.setPolicyMetrics(doc2, *enableBpfBlocking)
				m.policyReloads.Inc()
				logger.Info("policy_reloaded", "rule_count", len(doc2.Rules), "schema_version", doc2.SchemaVersion)
			}
		}
	}()

	procRoot := procRootFromEnv()
	attachedLibs := make(map[string]bool)
	logger.Info("discover_start", "proc_root", procRoot)
	discoverAndAttach(logger, procRoot, objs, attachedLibs, m)

	rd, err := ringbuf.NewReader(objs.Events)
	if err != nil {
		logger.Error("ringbuf_reader", "error", err.Error())
		os.Exit(1)
	}

	roll := rollbuf.New()

	go func() {
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				discoverAndAttach(logger, procRoot, objs, attachedLibs, m)
				n, err := roll.PruneDead(procRoot)
				if err != nil {
					logger.Warn("roll_prune_failed", "proc_root", procRoot, "error", err.Error())
					continue
				}
				if n > 0 {
					logger.Info("roll_buffers_pruned", "pids_removed", n, "proc_root", procRoot)
					m.rollPrunedPIDs.Add(float64(n))
				}
			}
		}
	}()

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		ready.Store(true)
		for {
			record, err := rd.Read()
			if err != nil {
				if errors.Is(err, ringbuf.ErrClosed) {
					return
				}
				m.ringbufReadErrs.Inc()
				logger.Warn("ringbuf_read_error", "error", err.Error())
				continue
			}

			var event SpectralEvent
			if err := binary.Read(bytes.NewReader(record.RawSample), binary.LittleEndian, &event); err != nil {
				logger.Warn("event_parse_error", "error", err.Error())
				continue
			}

			m.ringbufEvents.Inc()

			comm := string(bytes.TrimRight(unsafe.Slice((*byte)(unsafe.Pointer(&event.Comm[0])), len(event.Comm)), "\x00"))
			data := unsafe.Slice((*byte)(unsafe.Pointer(&event.Data[0])), len(event.Data))

			n := int(event.DataLen)
			if n > len(data) {
				n = len(data)
			}
			if n <= 0 {
				continue
			}
			chunk := append([]byte(nil), data[:n]...)

			buf := roll.AppendChunk(event.Pid, chunk)

			st := polHolder.Load()
			res := st.Scan(buf)
			if !res.Matched {
				continue
			}

			if al.Skip(comm) {
				continue
			}

			primary := res.Primary
			dedupeKey := fmt.Sprintf("%d:%s", event.Pid, primary.ID)
			if !alertDeduper.ShouldEmit(dedupeKey) {
				m.policyDedupeSuppressed.Inc()
				continue
			}

			if !limiter.allow(event.Pid) {
				m.policyAlertsRateLimited.Inc()
				continue
			}

			m.policyAlerts.Inc()
			kernelWipeEligible := primary.Action == policy.ActionBlock
			kernelWipeApplied := kernelWipeEligible && *enableBpfBlocking
			if kernelWipeEligible && !*enableBpfBlocking {
				m.policyBlockMatchObserveOnly.Inc()
			}
			doc := st.Document()
			logArgs := []any{
				"schema_version", doc.SchemaVersion,
				"rule_id", primary.ID,
				"matched_rule_ids", strings.Join(res.MatchedIDs, ","),
				"severity", primary.Severity,
				"action", policyengine.ActionString(primary.Action),
				"bpf_blocking_enabled", *enableBpfBlocking,
				"kernel_wipe_eligible", kernelWipeEligible,
				"kernel_wipe_applied", kernelWipeApplied,
				"comm", comm,
				"pid", event.Pid,
			}
			if *logPayloadSHA256 {
				sum := sha256.Sum256(buf)
				logArgs = append(logArgs, "payload_sha256", hex.EncodeToString(sum[:]))
			}
			if *logRedactedPreview {
				logArgs = append(logArgs, "redacted_preview", string(bytes.TrimRight(res.Redacted, "\x00")))
			}
			logger.Warn("policy_alert", logArgs...)
		}
	}()

	rbSize, _ := normalizeRingbufMaxEntries(uint32(*ringbufBytes))
	logger.Info("sensor_active",
		"version", Version,
		"git_commit", GitCommit,
		"build_time", BuildTime,
		"schema_version", doc.SchemaVersion,
		"rule_count", len(doc.Rules),
		"bpf_blocking", *enableBpfBlocking,
		"ringbuf_bytes", rbSize,
		"metrics_addr", metricsLn,
		"alert_window", (*alertWindow).String(),
		"alert_max_global", *alertMaxGlobal,
		"alert_max_per_pid", *alertMaxPerPID,
		"alert_dedupe_window", (*alertDedupeWindow).String(),
	)

	<-ctx.Done()
	logger.Info("shutdown_started")
	ready.Store(false)

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if srv != nil {
		_ = srv.Shutdown(shutdownCtx)
	}
	_ = rd.Close()
	wg.Wait()
	logger.Info("shutdown_complete")
}
