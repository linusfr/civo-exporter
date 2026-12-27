package collector

import (
	"github.com/prometheus/client_golang/prometheus"
)

var (
	volumeInfo = prometheus.NewDesc("civo_volume_info",
		"A volume; always 1.", []string{"region", "id", "name", "status", "volume_type", "cluster_id", "instance_id"}, nil)
	volumeSize = prometheus.NewDesc("civo_volume_size_bytes",
		"The volume's size.", []string{"region", "id", "name"}, nil)
	volumeAttached = prometheus.NewDesc("civo_volume_attached",
		"Whether the volume is attached to an instance.", []string{"region", "id", "name"}, nil)
	volumeCreated = prometheus.NewDesc("civo_volume_created_timestamp_seconds",
		"When the volume was created.", []string{"region", "id", "name"}, nil)
)

func volumeMetrics(c API, region string) ([]prometheus.Metric, error) {
	volumes, err := c.ListVolumes()
	if err != nil {
		return nil, wrap("list volumes", err)
	}
	var out []prometheus.Metric
	for _, v := range volumes {
		// Volume names are not unique (Kubernetes PVs reuse pvc-* names across clusters), so id is a label throughout.
		out = append(out,
			gauge(volumeInfo, 1, region, v.ID, v.Name, v.Status, v.VolumeType, v.ClusterID, v.InstanceID),
			gauge(volumeSize, float64(v.SizeGigabytes)*gib, region, v.ID, v.Name),
			gauge(volumeAttached, boolValue(v.InstanceID != ""), region, v.ID, v.Name),
		)
		if !v.CreatedAt.IsZero() {
			out = append(out, gauge(volumeCreated, float64(v.CreatedAt.Unix()), region, v.ID, v.Name))
		}
	}
	return out, nil
}
