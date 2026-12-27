// Package collector turns the Civo API's view of an account into Prometheus metrics.
package collector

import (
	"time"

	"github.com/civo/civogo"
)

// API is the part of civogo.Client the collectors read. Every call is a read.
type API interface {
	ListObjectStores() (*civogo.PaginatedObjectstores, error)
	GetObjectStoreStats(id string) (*civogo.ObjectStoreStats, error)
	ListVolumes() ([]civogo.Volume, error)
	ListLoadBalancers() ([]civogo.LoadBalancer, error)
	ListKubernetesClusters() (*civogo.PaginatedKubernetesClusters, error)
	ListDNSDomains() ([]civogo.DNSDomain, error)
	ListDNSRecords(domainID string) ([]civogo.DNSRecord, error)
	GetQuota() (*civogo.Quota, error)
	ListCharges(from, to time.Time) ([]civogo.Charge, error)
}

var _ API = (*civogo.Client)(nil)
