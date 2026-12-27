package collector

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

// A source reads one kind of resource and returns its metrics. Region is empty for account-wide sources.
type source struct {
	name   string
	region string
	read   func() ([]prometheus.Metric, error)
}

type result struct {
	metrics     []prometheus.Metric
	ok          bool
	duration    time.Duration
	lastSuccess time.Time
}

// Exporter reads the Civo API on its own schedule and serves the last result on every scrape. The Civo API is
// rate limited and slow enough that reading it per scrape would let Prometheus' interval decide the load.
type Exporter struct {
	sources []source
	logger  *slog.Logger

	mu      sync.RWMutex
	results map[string]result
}

// Collectors names every collector, in the order they run.
var Collectors = []string{"objectstores", "volumes", "kubernetes", "loadbalancers", "dns", "quota", "charges"}

// DefaultCollectors run when none are named. charges is left out: it needs a Civo role with billing access, which a
// key that only reads resources does not have.
var DefaultCollectors = Collectors[:len(Collectors)-1]

// Config selects what the exporter reads.
type Config struct {
	Regions []string
	// Collectors to run; DefaultCollectors when empty. A token whose Civo role cannot read some resources would
	// otherwise fail those collectors on every refresh.
	Collectors []string
	// Prices and Currency turn charged usage into civo_charge_cost.
	Prices   Prices
	Currency string
	// TaxRate (0.19 for 19 % VAT) is exported as civo_charge_tax_rate, so dashboards show costs net and gross
	// while the price table keeps Civo's list prices.
	TaxRate float64
}

// New builds an exporter over one client per region; account-wide resources (DNS, quota, charges) are read from the
// first.
func New(clients map[string]API, cfg Config, logger *slog.Logger) (*Exporter, error) {
	names := cfg.Collectors
	if len(names) == 0 {
		names = DefaultCollectors
	}
	enabled := map[string]bool{}
	for _, name := range names {
		if !slices.Contains(Collectors, name) {
			return nil, fmt.Errorf("unknown collector %q, want one of %v", name, Collectors)
		}
		enabled[name] = true
	}
	regions := cfg.Regions
	e := &Exporter{logger: logger, results: map[string]result{}}
	history := chargeHistory{}
	for i, region := range regions {
		c := clients[region]
		e.sources = append(e.sources,
			source{"objectstores", region, func() ([]prometheus.Metric, error) { return objectStoreMetrics(c, region) }},
			source{"volumes", region, func() ([]prometheus.Metric, error) { return volumeMetrics(c, region) }},
			source{"kubernetes", region, func() ([]prometheus.Metric, error) { return kubernetesMetrics(c, region) }},
			source{"loadbalancers", region, func() ([]prometheus.Metric, error) { return loadBalancerMetrics(c, region) }},
		)
		if i == 0 {
			e.sources = append(e.sources,
				source{"dns", "", func() ([]prometheus.Metric, error) { return dnsMetrics(c) }},
				source{"quota", "", func() ([]prometheus.Metric, error) { return quotaMetrics(c) }},
				source{"charges", "", func() ([]prometheus.Metric, error) {
					metrics, err := chargeMetrics(c, cfg.Prices, cfg.Currency, history, time.Now())
					if err != nil {
						return nil, err
					}
					return append(metrics, gauge(chargeTaxRate, cfg.TaxRate)), nil
				}},
			)
		}
	}
	e.sources = slices.DeleteFunc(e.sources, func(s source) bool { return !enabled[s.name] })
	return e, nil
}

func key(s source) string { return s.name + "/" + s.region }

// Refresh reads every source once. A failing source keeps its previous metrics, so one API error does not
// make resources vanish from dashboards; civo_exporter_collect_success says how fresh they are.
func (e *Exporter) Refresh() {
	for _, s := range e.sources {
		start := time.Now()
		metrics, err := s.read()
		elapsed := time.Since(start)

		e.mu.Lock()
		prev := e.results[key(s)]
		if err != nil {
			e.logger.Error("collect failed", "collector", s.name, "region", s.region, "err", err)
			prev.ok, prev.duration = false, elapsed
			e.results[key(s)] = prev
		} else {
			e.results[key(s)] = result{metrics: metrics, ok: true, duration: elapsed, lastSuccess: time.Now()}
		}
		e.mu.Unlock()
	}
}

// Run refreshes every interval until ctx ends.
func (e *Exporter) Run(ctx context.Context, interval time.Duration) {
	e.Refresh()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			e.Refresh()
		}
	}
}

var (
	collectSuccess = prometheus.NewDesc("civo_exporter_collect_success",
		"Whether the last read of this collector succeeded.", []string{"collector", "region"}, nil)
	collectDuration = prometheus.NewDesc("civo_exporter_collect_duration_seconds",
		"How long the last read of this collector took.", []string{"collector", "region"}, nil)
	lastSuccess = prometheus.NewDesc("civo_exporter_last_success_timestamp_seconds",
		"When this collector last read successfully.", []string{"collector", "region"}, nil)
)

// Describe sends nothing: the metric set follows the account's resources, so the exporter is an unchecked collector.
func (e *Exporter) Describe(chan<- *prometheus.Desc) {}

// Collect serves the metrics of the last refresh.
func (e *Exporter) Collect(ch chan<- prometheus.Metric) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	for _, s := range e.sources {
		r, seen := e.results[key(s)]
		if !seen {
			continue
		}
		for _, m := range r.metrics {
			ch <- m
		}
		ch <- prometheus.MustNewConstMetric(collectSuccess, prometheus.GaugeValue, boolValue(r.ok), s.name, s.region)
		ch <- prometheus.MustNewConstMetric(collectDuration, prometheus.GaugeValue, r.duration.Seconds(), s.name, s.region)
		if !r.lastSuccess.IsZero() {
			ch <- prometheus.MustNewConstMetric(lastSuccess, prometheus.GaugeValue, float64(r.lastSuccess.Unix()), s.name, s.region)
		}
	}
}

// Ready reports whether every source has been read at least once, successfully or not.
func (e *Exporter) Ready() bool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return len(e.results) == len(e.sources)
}

func boolValue(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

func gauge(desc *prometheus.Desc, value float64, labels ...string) prometheus.Metric {
	return prometheus.MustNewConstMetric(desc, prometheus.GaugeValue, value, labels...)
}

func wrap(what string, err error) error { return fmt.Errorf("%s: %w", what, err) }
