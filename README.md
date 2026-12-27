# civo-exporter

Prometheus exporter for a [Civo](https://www.civo.com) account, with a Helm chart that adds alerts and a Grafana
dashboard. It answers what Civo's dashboard does not warn about:

- object stores filling up (used bytes against their maximum size, from Civo's own stats);
- volumes that are attached to nothing, object stores that stay empty, and load balancers without backends or whose
  cluster is gone, all still billed;
- Kubernetes clusters that are not ready, have nodes that are not active, or run a version Civo has offered an
  upgrade from for weeks;
- account quotas close to their limit;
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

`existingSecret` holds the API key under `CIVO_TOKEN`. The exporter only reads; give it a key whose Civo role can read
the resources it collects, and limit `civo.collectors` to those if the role cannot read everything. Thresholds,
regions and labels for the Prometheus Operator and Grafana's sidecar are in [`chart/values.yaml`](chart/values.yaml).

## Develop

```sh
source bin/activate-hermit
just check                     # hooks, tests, chart, dashboard
CIVO_TOKEN=… just run          # against a real account
just dashboard                 # after editing scripts/dashboard.py
```

Releases are cut from conventional commits on `main`: image `ghcr.io/linusfr/civo-exporter`, chart
`oci://ghcr.io/linusfr/charts/civo-exporter`, both at the same version.
