# civo-exporter

Prometheus exporter for a [Civo](https://www.civo.com) account, with a Helm chart that adds alerts and a Grafana
dashboard. It answers what Civo's dashboard does not warn about:

- object stores filling up (used bytes against their maximum size, from Civo's own stats);
- volumes that are attached to nothing, object stores that stay empty, and load balancers without backends or whose
  cluster is gone, all still billed;
- Kubernetes clusters that are not ready, have nodes that are not active, or run a version Civo has offered an
  upgrade from for weeks;
- account quotas close to their limit;
- costs that grow from one month to the next, with a price table you provide;
- DNS domains and their records by type.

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
`civo_charge_cost` with the price table in `charges.prices`. `CivoCostIncrease` fires when this month runs well ahead of
last month; codes Civo charges that the table lacks show up in `civo_charge_unpriced`. `civo_charge_month_cost` covers
the last 12 calendar months at today's prices; closed months are read once per exporter start. The prices are yours to
keep current with [Civo's pricing](https://www.civo.com/pricing).

## Develop

```sh
source bin/activate-hermit
prek install --hook-type pre-commit --hook-type commit-msg   # once per clone
just check                     # hooks, tests, chart, dashboard
CIVO_TOKEN=… just run          # against a real account
just dashboard                 # after editing scripts/dashboard.py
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
