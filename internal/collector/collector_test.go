package collector

import (
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/civo/civogo"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	dto "github.com/prometheus/client_model/go"
)

type fakeAPI struct {
	stores    []civogo.ObjectStore
	stats     map[string]civogo.ObjectStoreStats
	volumes   []civogo.Volume
	clusters  []civogo.KubernetesCluster
	lbs       []civogo.LoadBalancer
	domains   []civogo.DNSDomain
	records   map[string][]civogo.DNSRecord
	quota     civogo.Quota
	charges   map[time.Time][]civogo.Charge
	volumeErr error
}

func (f *fakeAPI) ListObjectStores() (*civogo.PaginatedObjectstores, error) {
	return &civogo.PaginatedObjectstores{Items: f.stores}, nil
}

func (f *fakeAPI) GetObjectStoreStats(id string) (*civogo.ObjectStoreStats, error) {
	s := f.stats[id]
	return &s, nil
}

func (f *fakeAPI) ListVolumes() ([]civogo.Volume, error) { return f.volumes, f.volumeErr }

func (f *fakeAPI) ListLoadBalancers() ([]civogo.LoadBalancer, error) { return f.lbs, nil }

func (f *fakeAPI) ListKubernetesClusters() (*civogo.PaginatedKubernetesClusters, error) {
	return &civogo.PaginatedKubernetesClusters{Items: f.clusters}, nil
}

func (f *fakeAPI) ListDNSDomains() ([]civogo.DNSDomain, error) { return f.domains, nil }

func (f *fakeAPI) ListDNSRecords(id string) ([]civogo.DNSRecord, error) { return f.records[id], nil }

func (f *fakeAPI) GetQuota() (*civogo.Quota, error) { return &f.quota, nil }

func (f *fakeAPI) ListCharges(from, _ time.Time) ([]civogo.Charge, error) {
	return f.charges[from], nil
}

func account() *fakeAPI {
	return &fakeAPI{
		stores: []civogo.ObjectStore{{ID: "s1", Name: "backups", MaxSize: 500, Status: "ready", OwnerInfo: civogo.BucketOwner{Name: "backups-key"}}},
		stats:  map[string]civogo.ObjectStoreStats{"s1": {SizeKBUtilised: 2048, NumObjects: 3}},
		volumes: []civogo.Volume{
			{ID: "v1", Name: "pvc-a", Status: "attached", InstanceID: "i1", SizeGigabytes: 10, CreatedAt: time.Unix(1700000000, 0)},
			{ID: "v2", Name: "pvc-b", Status: "available", SizeGigabytes: 20},
		},
		clusters: []civogo.KubernetesCluster{{
			ID: "k1", Name: "prod", Version: "1.30.0-k3s1", Status: "ACTIVE", Ready: true, UpgradeAvailableTo: "1.31.0-k3s1",
			Pools: []civogo.KubernetesPool{{ID: "pool-a", Count: 2, Size: "g4s.kube.medium", Instances: []civogo.KubernetesInstance{
				{Hostname: "node-1", Status: "ACTIVE"}, {ID: "i-2", Status: "BUILDING"},
			}}},
		}},
		lbs: []civogo.LoadBalancer{
			{ID: "lb1", Name: "ingress", State: "available", ClusterID: "k1", ServiceName: "ingress-nginx",
				Backends: []civogo.LoadBalancerBackend{{IP: "10.0.0.1"}, {IP: "10.0.0.2"}}},
			{ID: "lb2", Name: "leftover", State: "available", ClusterID: "k-gone"},
		},
		domains: []civogo.DNSDomain{{ID: "d1", Name: "example.com", Verified: true}},
		records: map[string][]civogo.DNSRecord{"d1": {{Type: "A"}, {Type: "a"}, {Type: "txt"}}},
		quota:   civogo.Quota{ObjectStoreGigabytesLimit: 1000, ObjectStoreGigabytesUsage: 500},
	}
}

func newExporter(api API, collectors ...string) *Exporter {
	e, err := New(map[string]API{"FRA1": api}, Config{Regions: []string{"FRA1"}, Collectors: collectors},
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		panic(err)
	}
	return e
}

func TestCollectorSelection(t *testing.T) {
	e := newExporter(account(), "dns", "quota")
	e.Refresh()
	if n := testutil.CollectAndCount(e, "civo_volume_size_bytes"); n != 0 {
		t.Fatalf("volumes collected although not selected: %d", n)
	}
	if n := testutil.CollectAndCount(e, "civo_exporter_collect_success"); n != 2 {
		t.Fatalf("collect_success series = %d, want 2", n)
	}
	if !e.Ready() {
		t.Fatal("not ready after reading the selected collectors")
	}
}

func TestUnknownCollector(t *testing.T) {
	cfg := Config{Regions: []string{"FRA1"}, Collectors: []string{"volume"}}
	if _, err := New(map[string]API{"FRA1": account()}, cfg, slog.Default()); err == nil {
		t.Fatal("unknown collector accepted")
	}
}

func TestMetrics(t *testing.T) {
	e := newExporter(account())
	e.Refresh()

	want := `
# HELP civo_objectstore_used_bytes Bytes the object store uses, as Civo bills them.
# TYPE civo_objectstore_used_bytes gauge
civo_objectstore_used_bytes{name="backups",region="FRA1"} 2.097152e+06
# HELP civo_objectstore_max_size_bytes The object store's maximum size.
# TYPE civo_objectstore_max_size_bytes gauge
civo_objectstore_max_size_bytes{name="backups",region="FRA1"} 5.36870912e+11
# HELP civo_volume_attached Whether the volume is attached to an instance.
# TYPE civo_volume_attached gauge
civo_volume_attached{id="v1",name="pvc-a",region="FRA1"} 1
civo_volume_attached{id="v2",name="pvc-b",region="FRA1"} 0
# HELP civo_kubernetes_cluster_upgrade_available Whether Civo offers an upgrade; the label names the version.
# TYPE civo_kubernetes_cluster_upgrade_available gauge
civo_kubernetes_cluster_upgrade_available{name="prod",region="FRA1",to="1.31.0-k3s1",version="1.30.0-k3s1"} 1
# HELP civo_kubernetes_node_info A node of a pool, with its Civo status; always 1.
# TYPE civo_kubernetes_node_info gauge
civo_kubernetes_node_info{cluster="prod",node="i-2",pool="pool-a",region="FRA1",status="BUILDING"} 1
civo_kubernetes_node_info{cluster="prod",node="node-1",pool="pool-a",region="FRA1",status="ACTIVE"} 1
# HELP civo_dns_records DNS records of the domain, by type.
# TYPE civo_dns_records gauge
civo_dns_records{domain="example.com",type="A"} 2
civo_dns_records{domain="example.com",type="TXT"} 1
# HELP civo_loadbalancer_backends Backends the load balancer forwards to.
# TYPE civo_loadbalancer_backends gauge
civo_loadbalancer_backends{id="lb1",name="ingress",region="FRA1"} 2
civo_loadbalancer_backends{id="lb2",name="leftover",region="FRA1"} 0
`
	names := []string{
		"civo_objectstore_used_bytes", "civo_objectstore_max_size_bytes", "civo_volume_attached",
		"civo_kubernetes_cluster_upgrade_available", "civo_kubernetes_node_info", "civo_dns_records",
		"civo_loadbalancer_backends",
	}
	if err := testutil.CollectAndCompare(e, strings.NewReader(want), names...); err != nil {
		t.Fatal(err)
	}
	if !e.Ready() {
		t.Fatal("exporter not ready after a refresh")
	}
}

func TestQuotaPerResource(t *testing.T) {
	e := newExporter(account())
	e.Refresh()
	if got := testutil.ToFloat64(only(t, e, "civo_quota_usage", "objectstore_gb")); got != 500 {
		t.Fatalf("objectstore_gb usage = %v, want 500", got)
	}
}

func TestFailedReadKeepsPreviousMetrics(t *testing.T) {
	api := account()
	e := newExporter(api)
	e.Refresh()

	api.volumeErr = errors.New("503")
	api.volumes = nil
	e.Refresh()

	if n := testutil.CollectAndCount(e, "civo_volume_size_bytes"); n != 2 {
		t.Fatalf("volumes after a failed read = %d, want the 2 from before", n)
	}
	if got := testutil.ToFloat64(only(t, e, "civo_exporter_collect_success", "volumes")); got != 0 {
		t.Fatalf("collect_success for volumes = %v, want 0", got)
	}
}

func TestNotReadyBeforeFirstRefresh(t *testing.T) {
	if newExporter(account()).Ready() {
		t.Fatal("ready before any read")
	}
}

// only returns the single metric of name whose labels include value.
func only(t *testing.T, c prometheus.Collector, name, value string) prometheus.Collector {
	t.Helper()
	ch := make(chan prometheus.Metric, 1000)
	c.Collect(ch)
	close(ch)
	for m := range ch {
		desc := m.Desc().String()
		if strings.Contains(desc, `"`+name+`"`) && strings.Contains(metricString(m), `"`+value+`"`) {
			return constCollector{m}
		}
	}
	t.Fatalf("no %s with %q", name, value)
	return nil
}

func metricString(m prometheus.Metric) string {
	var out dto.Metric
	_ = m.Write(&out)
	var b strings.Builder
	for _, l := range out.GetLabel() {
		b.WriteString(`"` + l.GetValue() + `" `)
	}
	return b.String()
}

type constCollector struct{ m prometheus.Metric }

// constMetrics serves a fixed set of metrics.
type constMetrics []prometheus.Metric

func (c constMetrics) Describe(ch chan<- *prometheus.Desc) {
	for _, m := range c {
		ch <- m.Desc()
	}
}

func (c constMetrics) Collect(ch chan<- prometheus.Metric) {
	for _, m := range c {
		ch <- m
	}
}

func (c constCollector) Describe(ch chan<- *prometheus.Desc) { ch <- c.m.Desc() }
func (c constCollector) Collect(ch chan<- prometheus.Metric) { ch <- c.m }
