// Command fakecivo serves a made-up Civo account on the API paths the exporter reads, for the demo stack and the
// README screenshots. Every name and number is invented.
package main

import (
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/civo/civogo"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

type store struct {
	id, name    string
	maxGB, used int64
	objects     int64
}

var stores = []store{
	{"os-1", "shop-media", 500, 412_000_000, 1_840_000},
	{"os-2", "shop-backups", 1000, 655_000_000, 9_200},
	{"os-3", "ci-cache", 500, 120_000_000, 2_400},
	{"os-4", "analytics-exports", 500, 0, 0},
}

func main() {
	http.HandleFunc("/v2/objectstores", func(w http.ResponseWriter, _ *http.Request) {
		items := []civogo.ObjectStore{}
		for _, s := range stores {
			items = append(items, civogo.ObjectStore{ID: s.id, Name: s.name, MaxSize: int(s.maxGB), Status: "ready",
				OwnerInfo: civogo.BucketOwner{Name: s.name + "-key"}})
		}
		write(w, civogo.PaginatedObjectstores{Page: 1, PerPage: 100, Pages: 1, Items: items})
	})
	http.HandleFunc("/v2/objectstores/", func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/v2/objectstores/"), "/stats")
		for _, s := range stores {
			if s.id == id {
				// Grows a little every minute, so the time series panel has a slope.
				used := s.used
				if used > 0 {
					used += time.Now().Unix() % 3600 * 50 * int64(len(s.name))
				}
				write(w, civogo.ObjectStoreStats{SizeKBUtilised: used, MaxSizeKB: s.maxGB << 20, NumObjects: s.objects})
				return
			}
		}
		http.NotFound(w, r)
	})
	http.HandleFunc("/v2/volumes", func(w http.ResponseWriter, _ *http.Request) {
		old := time.Now().AddDate(0, 0, -21)
		write(w, []civogo.Volume{
			{ID: "vol-1", Name: "pvc-postgres-0", SizeGigabytes: 50, Status: "attached", InstanceID: "node-1", ClusterID: "k8s-1", CreatedAt: old},
			{ID: "vol-2", Name: "pvc-postgres-1", SizeGigabytes: 50, Status: "attached", InstanceID: "node-2", ClusterID: "k8s-1", CreatedAt: old},
			{ID: "vol-3", Name: "pvc-redis-0", SizeGigabytes: 10, Status: "attached", InstanceID: "node-3", ClusterID: "k8s-1", CreatedAt: old},
			{ID: "vol-4", Name: "pvc-search-old", SizeGigabytes: 100, Status: "available", ClusterID: "k8s-2", CreatedAt: old},
		})
	})
	http.HandleFunc("/v2/loadbalancers", func(w http.ResponseWriter, _ *http.Request) {
		write(w, []civogo.LoadBalancer{
			{ID: "lb-1", Name: "shop-prod-ingress", State: "available", ClusterID: "k8s-1", ServiceName: "ingress",
				Backends: []civogo.LoadBalancerBackend{{IP: "10.0.0.11"}, {IP: "10.0.0.12"}, {IP: "10.0.0.13"}}},
			{ID: "lb-2", Name: "shop-staging-ingress", State: "available", ClusterID: "k8s-2", ServiceName: "ingress",
				Backends: []civogo.LoadBalancerBackend{{IP: "10.1.0.11"}}},
			{ID: "lb-3", Name: "legacy-api", State: "available", ServiceName: "legacy-api"},
		})
	})
	http.HandleFunc("/v2/kubernetes/clusters", func(w http.ResponseWriter, _ *http.Request) {
		ready := []civogo.Condition{{Type: "ControlPlaneReady", Status: metav1.ConditionTrue, Reason: "Ready"}}
		cluster := func(id, name string, nodes []string, notReady string) civogo.KubernetesCluster {
			var inst []civogo.KubernetesInstance
			for _, n := range nodes {
				status := "ACTIVE"
				if n == notReady {
					status = "BUILDING"
				}
				inst = append(inst, civogo.KubernetesInstance{ID: n, Hostname: n, Status: status})
			}
			return civogo.KubernetesCluster{ID: id, Name: name, Version: "1.33.4-k3s1", Status: "ACTIVE", Ready: true,
				ClusterType: "k3s", CNIPlugin: "flannel", UpgradeAvailableTo: "1.34.1-k3s1", Conditions: ready,
				Pools: []civogo.KubernetesPool{{ID: "pool-" + id, Count: len(nodes), Size: "g4s.kube.medium", Instances: inst}}}
		}
		write(w, civogo.PaginatedKubernetesClusters{Page: 1, PerPage: 100, Pages: 1, Items: []civogo.KubernetesCluster{
			cluster("k8s-1", "shop-prod", []string{"shop-prod-a", "shop-prod-b", "shop-prod-c"}, ""),
			cluster("k8s-2", "shop-staging", []string{"shop-staging-a", "shop-staging-b"}, "shop-staging-b"),
		}})
	})
	http.HandleFunc("/v2/dns", func(w http.ResponseWriter, _ *http.Request) {
		write(w, []civogo.DNSDomain{{ID: "dns-1", Name: "example-shop.com", Verified: true}, {ID: "dns-2", Name: "example-shop.dev", Verified: true}})
	})
	http.HandleFunc("/v2/dns/", func(w http.ResponseWriter, r *http.Request) {
		n := 4
		if strings.Contains(r.URL.Path, "dns-1") {
			n = 9
		}
		var records []civogo.DNSRecord
		for i := 0; i < n; i++ {
			t := civogo.DNSRecordType(civogo.DNSRecordTypeA)
			if i%3 == 0 {
				t = civogo.DNSRecordType(civogo.DNSRecordTypeCName)
			}
			records = append(records, civogo.DNSRecord{ID: "r", Type: t})
		}
		write(w, records)
	})
	http.HandleFunc("/v2/quota", func(w http.ResponseWriter, _ *http.Request) {
		write(w, civogo.Quota{InstanceCountLimit: 16, InstanceCountUsage: 5, CPUCoreLimit: 64, CPUCoreUsage: 20,
			RAMMegabytesLimit: 131072, RAMMegabytesUsage: 40960, DiskGigabytesLimit: 2000, DiskGigabytesUsage: 210,
			DiskVolumeCountLimit: 32, DiskVolumeCountUsage: 4, PublicIPAddressLimit: 8, PublicIPAddressUsage: 3,
			NetworkCountLimit: 10, NetworkCountUsage: 2, LoadBalancerCountLimit: 8, LoadBalancerCountUsage: 3,
			ObjectStoreGigabytesLimit: 4000, ObjectStoreGigabytesUsage: 2500, SecurityGroupLimit: 20, SecurityGroupUsage: 6})
	})
	http.HandleFunc("/v2/charges", func(w http.ResponseWriter, r *http.Request) {
		from, _ := time.Parse(time.RFC3339, r.URL.Query().Get("from"))
		to, _ := time.Parse(time.RFC3339, r.URL.Query().Get("to"))
		hours := int(to.Sub(from).Hours())
		// The account grew over the year: one node more every four months.
		now := time.Now()
		monthsAgo := (now.Year()-from.Year())*12 + int(now.Month()-from.Month())
		nodes := 3 + (12-monthsAgo)/4
		write(w, []civogo.Charge{
			{Code: "kube-node-g4s.kube.medium", NumHours: nodes * hours},
			{Code: "loadbalancer", NumHours: 3 * hours},
			{Code: "volume", NumHours: 4 * hours, SizeGigabytes: 52},
			{Code: "objectstore", NumHours: 4 * hours, SizeGigabytes: 625},
		})
	})
	log.Fatal(http.ListenAndServe(":8080", nil))
}

func write(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Print(err)
	}
}
