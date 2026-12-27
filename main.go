// civo-exporter serves the state of a Civo account as Prometheus metrics.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/civo/civogo"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/linusfr/civo-exporter/internal/collector"
)

var version = "dev"

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "civo-exporter:", err)
		os.Exit(1)
	}
}

func run() error {
	listen := flag.String("listen", envOr("LISTEN_ADDRESS", ":9877"), "address to serve metrics on (LISTEN_ADDRESS)")
	regions := flag.String("regions", envOr("CIVO_REGIONS", "FRA1"), "comma-separated Civo regions (CIVO_REGIONS)")
	interval := flag.Duration("interval", durationEnv("REFRESH_INTERVAL", 5*time.Minute), "how often to read the Civo API (REFRESH_INTERVAL)")
	collectorList := flag.String("collectors", os.Getenv("COLLECTORS"),
		"comma-separated collectors to run, all when empty: "+strings.Join(collector.Collectors, ", ")+" (COLLECTORS)")
	apiURL := flag.String("api-url", envOr("CIVO_API_URL", "https://api.civo.com"), "Civo API URL (CIVO_API_URL)")
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Println(version)
		return nil
	}

	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	token := os.Getenv("CIVO_TOKEN")
	if token == "" {
		return errors.New("CIVO_TOKEN is required")
	}

	regionList := splitList(*regions)
	if len(regionList) == 0 {
		return errors.New("at least one region is required")
	}
	clients := map[string]collector.API{}
	for _, region := range regionList {
		c, err := civogo.NewClientWithURL(token, *apiURL, region)
		if err != nil {
			return fmt.Errorf("civo client for %s: %w", region, err)
		}
		c.SetUserAgent(&civogo.Component{Name: "civo-exporter", Version: version})
		clients[region] = c
	}

	exporter, err := collector.New(clients, regionList, splitNames(*collectorList), logger)
	if err != nil {
		return err
	}
	registry := prometheus.NewRegistry()
	registry.MustRegister(exporter, collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go exporter.Run(ctx, *interval)

	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.HandlerFor(registry, promhttp.HandlerOpts{}))
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok\n")) })
	mux.HandleFunc("/readyz", func(w http.ResponseWriter, _ *http.Request) {
		if !exporter.Ready() {
			http.Error(w, "first read of the Civo API still running", http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("ok\n"))
	})
	server := &http.Server{Addr: *listen, Handler: mux, ReadHeaderTimeout: 10 * time.Second}

	logger.Info("serving", "listen", *listen, "regions", regionList, "collectors", *collectorList, "interval", interval.String(), "version", version)
	errs := make(chan error, 1)
	go func() { errs <- server.ListenAndServe() }()
	select {
	case err := <-errs:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return server.Shutdown(shutdown)
	}
}

func envOr(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

func durationEnv(name string, fallback time.Duration) time.Duration {
	if d, err := time.ParseDuration(os.Getenv(name)); err == nil && d > 0 {
		return d
	}
	return fallback
}

func splitNames(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, strings.ToLower(part))
		}
	}
	return out
}

func splitList(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, strings.ToUpper(part))
		}
	}
	return out
}
