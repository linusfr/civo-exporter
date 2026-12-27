package collector

import (
	"github.com/prometheus/client_golang/prometheus"
)

var (
	loadBalancerInfo = prometheus.NewDesc("civo_loadbalancer_info",
		"A load balancer; always 1. cluster_id and service_name are set for those a Kubernetes Service created.",
		[]string{"region", "id", "name", "state", "cluster_id", "service_name"}, nil)
	loadBalancerBackends = prometheus.NewDesc("civo_loadbalancer_backends",
		"Backends the load balancer forwards to.", []string{"region", "id", "name"}, nil)
)

func loadBalancerMetrics(c API, region string) ([]prometheus.Metric, error) {
	lbs, err := c.ListLoadBalancers()
	if err != nil {
		return nil, wrap("list load balancers", err)
	}
	var out []prometheus.Metric
	for _, lb := range lbs {
		out = append(out,
			gauge(loadBalancerInfo, 1, region, lb.ID, lb.Name, lb.State, lb.ClusterID, lb.ServiceName),
			gauge(loadBalancerBackends, float64(len(lb.Backends)), region, lb.ID, lb.Name),
		)
	}
	return out, nil
}
