package collector

import (
	"github.com/prometheus/client_golang/prometheus"
)

var (
	objectStoreInfo = prometheus.NewDesc("civo_objectstore_info",
		"An object store; always 1.", []string{"region", "id", "name", "status", "credential"}, nil)
	objectStoreMaxSize = prometheus.NewDesc("civo_objectstore_max_size_bytes",
		"The object store's maximum size.", []string{"region", "name"}, nil)
	objectStoreUsed = prometheus.NewDesc("civo_objectstore_used_bytes",
		"Bytes the object store uses, as Civo bills them.", []string{"region", "name"}, nil)
	objectStoreObjects = prometheus.NewDesc("civo_objectstore_objects",
		"Objects in the object store.", []string{"region", "name"}, nil)
)

func objectStoreMetrics(c API, region string) ([]prometheus.Metric, error) {
	stores, err := c.ListObjectStores()
	if err != nil {
		return nil, wrap("list object stores", err)
	}
	var out []prometheus.Metric
	for _, s := range stores.Items {
		out = append(out,
			gauge(objectStoreInfo, 1, region, s.ID, s.Name, s.Status, s.OwnerInfo.Name),
			gauge(objectStoreMaxSize, float64(s.MaxSize)*gib, region, s.Name),
		)
		stats, err := c.GetObjectStoreStats(s.ID)
		if err != nil {
			return nil, wrap("object store stats of "+s.Name, err)
		}
		out = append(out,
			gauge(objectStoreUsed, float64(stats.SizeKBUtilised)*kib, region, s.Name),
			gauge(objectStoreObjects, float64(stats.NumObjects), region, s.Name),
		)
	}
	return out, nil
}

const (
	kib = 1024
	gib = 1024 * 1024 * 1024
)
