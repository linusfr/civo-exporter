package collector

import (
	"strings"

	"github.com/civo/civogo"
	"github.com/prometheus/client_golang/prometheus"
)

var (
	dnsDomainInfo = prometheus.NewDesc("civo_dns_domain_info",
		"A DNS domain; always 1.", []string{"id", "domain"}, nil)
	dnsDomainVerified = prometheus.NewDesc("civo_dns_domain_verified",
		"Whether the account has proved it owns the domain.", []string{"domain"}, nil)
	dnsRecords = prometheus.NewDesc("civo_dns_records",
		"DNS records of the domain, by type.", []string{"domain", "type"}, nil)
	quotaLimit = prometheus.NewDesc("civo_quota_limit",
		"The account's limit for the resource.", []string{"resource"}, nil)
	quotaUsage = prometheus.NewDesc("civo_quota_usage",
		"The account's use of the resource.", []string{"resource"}, nil)
)

func dnsMetrics(c API) ([]prometheus.Metric, error) {
	domains, err := c.ListDNSDomains()
	if err != nil {
		return nil, wrap("list dns domains", err)
	}
	var out []prometheus.Metric
	for _, d := range domains {
		out = append(out,
			gauge(dnsDomainInfo, 1, d.ID, d.Name),
			gauge(dnsDomainVerified, boolValue(d.Verified), d.Name),
		)
		records, err := c.ListDNSRecords(d.ID)
		if err != nil {
			return nil, wrap("dns records of "+d.Name, err)
		}
		byType := map[string]int{}
		for _, r := range records {
			// Civo returns record types in the case they were created with, so "A" and "a" are the same type.
			byType[strings.ToUpper(string(r.Type))]++
		}
		for t, n := range byType {
			out = append(out, gauge(dnsRecords, float64(n), d.Name, t))
		}
	}
	return out, nil
}

func quotaMetrics(c API) ([]prometheus.Metric, error) {
	q, err := c.GetQuota()
	if err != nil {
		return nil, wrap("get quota", err)
	}
	var out []prometheus.Metric
	for _, r := range quotaResources(q) {
		out = append(out, gauge(quotaLimit, float64(r.limit), r.name), gauge(quotaUsage, float64(r.usage), r.name))
	}
	return out, nil
}

type quotaResource struct {
	name         string
	limit, usage int
}

func quotaResources(q *civogo.Quota) []quotaResource {
	return []quotaResource{
		{"instances", q.InstanceCountLimit, q.InstanceCountUsage},
		{"cpu_cores", q.CPUCoreLimit, q.CPUCoreUsage},
		{"ram_mb", q.RAMMegabytesLimit, q.RAMMegabytesUsage},
		{"disk_gb", q.DiskGigabytesLimit, q.DiskGigabytesUsage},
		{"volumes", q.DiskVolumeCountLimit, q.DiskVolumeCountUsage},
		{"snapshots", q.DiskSnapshotCountLimit, q.DiskSnapshotCountUsage},
		{"public_ips", q.PublicIPAddressLimit, q.PublicIPAddressUsage},
		{"subnets", q.SubnetCountLimit, q.SubnetCountUsage},
		{"networks", q.NetworkCountLimit, q.NetworkCountUsage},
		{"security_groups", q.SecurityGroupLimit, q.SecurityGroupUsage},
		{"security_group_rules", q.SecurityGroupRuleLimit, q.SecurityGroupRuleUsage},
		{"ports", q.PortCountLimit, q.PortCountUsage},
		{"load_balancers", q.LoadBalancerCountLimit, q.LoadBalancerCountUsage},
		{"objectstore_gb", q.ObjectStoreGigabytesLimit, q.ObjectStoreGigabytesUsage},
		{"databases", q.DatabaseCountLimit, q.DatabaseCountUsage},
		{"database_snapshots", q.DatabaseSnapshotCountLimit, q.DatabaseSnapshotCountUsage},
		{"database_cpu_cores", q.DatabaseCPUCoreLimit, q.DatabaseCPUCoreUsage},
		{"database_ram_mb", q.DatabaseRAMMegabytesLimit, q.DatabaseRAMMegabytesUsage},
		{"database_disk_gb", q.DatabaseDiskGigabytesLimit, q.DatabaseDiskGigabytesUsage},
	}
}
