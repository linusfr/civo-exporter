package collector

import (
	"github.com/prometheus/client_golang/prometheus"
)

var (
	clusterInfo = prometheus.NewDesc("civo_kubernetes_cluster_info",
		"A Kubernetes cluster; always 1.", []string{"region", "id", "name", "version", "status", "cluster_type", "cni"}, nil)
	clusterReady = prometheus.NewDesc("civo_kubernetes_cluster_ready",
		"Whether Civo reports the cluster ready.", []string{"region", "name"}, nil)
	clusterUpgrade = prometheus.NewDesc("civo_kubernetes_cluster_upgrade_available",
		"Whether Civo offers an upgrade; the label names the version.", []string{"region", "name", "version", "to"}, nil)
	clusterCondition = prometheus.NewDesc("civo_kubernetes_cluster_condition",
		"A cluster condition as Civo reports it; 1 when its status is True.", []string{"region", "name", "type", "reason"}, nil)
	poolNodesDesired = prometheus.NewDesc("civo_kubernetes_pool_nodes_desired",
		"Nodes the pool should have.", []string{"region", "cluster", "pool", "size"}, nil)
	nodeInfo = prometheus.NewDesc("civo_kubernetes_node_info",
		"A node of a pool, with its Civo status; always 1.", []string{"region", "cluster", "pool", "node", "status"}, nil)
)

func kubernetesMetrics(c API, region string) ([]prometheus.Metric, error) {
	clusters, err := c.ListKubernetesClusters()
	if err != nil {
		return nil, wrap("list kubernetes clusters", err)
	}
	var out []prometheus.Metric
	for _, k := range clusters.Items {
		out = append(out,
			gauge(clusterInfo, 1, region, k.ID, k.Name, k.Version, k.Status, k.ClusterType, k.CNIPlugin),
			gauge(clusterReady, boolValue(k.Ready), region, k.Name),
			gauge(clusterUpgrade, boolValue(k.UpgradeAvailableTo != ""), region, k.Name, k.Version, k.UpgradeAvailableTo),
		)
		for _, cond := range k.Conditions {
			out = append(out, gauge(clusterCondition, boolValue(string(cond.Status) == "True"), region, k.Name, cond.Type, cond.Reason))
		}
		for _, p := range k.Pools {
			out = append(out, gauge(poolNodesDesired, float64(p.Count), region, k.Name, p.ID, p.Size))
			for _, n := range p.Instances {
				name := n.Hostname
				if name == "" {
					name = n.ID
				}
				out = append(out, gauge(nodeInfo, 1, region, k.Name, p.ID, name, n.Status))
			}
		}
	}
	return out, nil
}
