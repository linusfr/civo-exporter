# civo-exporter

[![CI](https://github.com/linusfr/civo-exporter/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/linusfr/civo-exporter/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/linusfr/civo-exporter)](https://github.com/linusfr/civo-exporter/releases/latest)
[![License](https://img.shields.io/github/license/linusfr/civo-exporter)](LICENSE)

Prometheus exporter for a [Civo](https://www.civo.com) account, with a Helm chart that adds alerts and a Grafana
dashboard. It shows what Civo bills and warns about what its dashboard does not:

- **Costs**: this month against the same days of last month, the last 12 months by charge code, net and gross.
- **Waste**: volumes attached to nothing, object stores that stay empty, load balancers without backends or whose
  cluster is gone.
- **Capacity**: object stores filling up against their maximum size, account quotas close to their limit.
- **Kubernetes**: clusters that are not ready, nodes that are not active, versions Civo has offered an upgrade from for
  weeks.
- **DNS**: domains and their records by type.

![The Grafana dashboard with a made-up account](docs/dashboard.png)

The exporter reads the Civo API every 5 minutes (`REFRESH_INTERVAL`) and serves the last read on every scrape. A failed
read keeps the previous metrics and sets `civo_exporter_collect_success` to 0. Metrics are prefixed `civo_`;
`curl localhost:9877/metrics` lists them with their help texts.

## Install

```sh
helm install civo-exporter oci://ghcr.io/linusfr/charts/civo-exporter \
  --set existingSecret=civo-api \
  --set serviceMonitor.enabled=true \
  --set prometheusRule.enabled=true \
  --set dashboard.enabled=true
```

`existingSecret` holds the API key under `CIVO_TOKEN`. Thresholds, regions and labels for the Prometheus Operator and
Grafana's sidecar are in [`chart/values.yaml`](chart/values.yaml).

To look around first, `just demo` runs the exporter against a made-up account with Prometheus and the dashboard at
<http://localhost:3000>; it needs Docker.

### Alerts

| Alert | Fires when |
|---|---|
| `CivoObjectStoreFillingUp` | an object store passes 80 % (warning) or 90 % (critical) of its maximum size |
| `CivoObjectStoreUnhealthy`, `CivoObjectStoreEmpty` | an object store is not ready, or has held no object for 7 days |
| `CivoObjectStoreIdle` | an object store's size and object count have not changed for 14 days; Civo reports no reads |
| `CivoVolumeUnattached` | a volume older than 7 days is attached to nothing |
| `CivoLoadBalancerOrphaned`, `CivoLoadBalancerNoBackends` | a load balancer's cluster is gone, or it has had no backend for a day |
| `CivoKubernetesClusterNotReady`, `CivoKubernetesNodeNotActive` | a cluster is not ready, or a node not active |
| `CivoKubernetesClusterOutdated` | an upgrade has been available for 30 days |
| `CivoQuotaNearLimit` | an account quota passes 90 % |
| `CivoCostIncrease`, `CivoChargeUnpriced` | this month runs 25 % ahead of last month, or Civo charges a code without a price |
| `CivoExporterCollectFailing`, `CivoExporterAbsent` | the exporter cannot read the API, or is not scraped |

Each threshold is a value under `prometheusRule` in [`chart/values.yaml`](chart/values.yaml).

### A read-only API key

A Civo API key belongs to a user and a team, and can do what that team's role allows. To give the exporter a key
that only reads:

1. Under *Teams → Manage roles*, create a role with the viewer permissions *Kubernetes Viewer*, *Loadbalancer
   Viewer*, *objectstore Viewer*, *DNS Viewer* and *Volume Viewer*. Quota needs no permission.
2. Create a team with that role and add the user the exporter runs as, usually a machine user.
3. Logged in as that user, copy the key listed under the team's name in *Profile → Security*.

If the role leaves out some of these permissions, set `civo.collectors` to the collectors it allows; the others
would fail on every refresh.

### Costs

Civo's API reports what it charges in hours (and GB-hours for volumes), never in money. With `charges.enabled` the
exporter reads those charges for this month, the same days of last month and last month in full, and turns them into
`civo_charge_cost` with Civo's list prices for the first region in `civo.regions`. The exporter carries them in
[`prices.json`](internal/collector/prices.json), which a monthly workflow refreshes from
[civo.com/pricing](https://www.civo.com/pricing) and releases when they change; `charges.prices` overrides single
codes, for example negotiated prices. `CivoCostIncrease` fires when this month runs well ahead of
last month; codes Civo charges that the table lacks show up in `civo_charge_unpriced`. `civo_charge_month_cost` covers
the last 12 calendar months at today's prices; closed months are read once per exporter start.

Costs are net. Civo adds VAT on the invoice by the billing address; set `charges.taxRate` (for example `0.19`) and the
dashboard shows each cost net and gross.

## Develop

```sh
source bin/activate-hermit
prek install --hook-type pre-commit --hook-type commit-msg   # once per clone
just check                     # hooks, tests, chart, dashboard
CIVO_TOKEN=… just run          # against a real account
just dashboard                 # after editing scripts/dashboard.py
just demo && just screenshots  # refresh docs/*.png after dashboard changes, with ten minutes of demo data
```

Every merge to `main` releases the image `ghcr.io/linusfr/civo-exporter` and the chart
`oci://ghcr.io/linusfr/charts/civo-exporter` at the same version, which the conventional commits since the last
release decide:

| Commit | Release |
|---|---|
| `feat!:` or a `BREAKING CHANGE:` footer | major |
| `feat:` | minor |
| `fix:` | patch |
| `chore:`, `docs:`, `ci:`, `test:`, `refactor:`, … | none |

Dependabot commits Go module and base image updates as `fix`, so they release; Action and hook updates as `chore`.
