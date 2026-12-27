"""Writes chart/dashboards/civo.json. Edit this, not the JSON: `just dashboard`."""

import json
from pathlib import Path

DS = {"type": "prometheus", "uid": "${datasource}"}


def panel(pid, title, kind, x, y, w, h, targets=(), **extra):
    p = {
        "id": pid,
        "title": title,
        "type": kind,
        "datasource": DS,
        "gridPos": {"x": x, "y": y, "w": w, "h": h},
        "targets": [{"datasource": DS, "refId": chr(65 + i), **t} for i, t in enumerate(targets)],
    }
    p.update(extra)
    return p


def table(expr, rename, hide=()):
    """An instant table query whose label columns are renamed and the rest hidden."""
    return {
        "targets": [{"expr": expr, "format": "table", "instant": True}],
        "transformations": [
            {
                "id": "organize",
                "options": {
                    "excludeByName": {"Time": True, "__name__": True, "job": True, "instance": True, "namespace": True,
                                      "pod": True, "service": True, "endpoint": True, "container": True,
                                      **{h: True for h in hide}},
                    "renameByName": rename,
                },
            }
        ],
    }


def net_gross(by, selector):
    """A table of net cost and gross cost (net plus civo_charge_tax_rate) per value of the label by."""
    # max first: after an exporter restart the old pod's series overlap the new pod's for a few minutes.
    net = f"sum by ({by}) (max by (period, code, currency) ({selector}))"
    gross = f"{net} * scalar(1 + (max(civo_charge_tax_rate) or vector(0)))"
    return {
        "targets": [{"expr": f"sort_desc({net})", "format": "table", "instant": True},
                    {"expr": gross, "format": "table", "instant": True}],
        "transformations": [
            {"id": "merge", "options": {}},
            {"id": "organize", "options": {"excludeByName": {"Time": True},
                                           "renameByName": {"Value #A": "net", "Value #B": "gross"}}},
        ],
        "fieldConfig": {"defaults": {"decimals": 2}, "overrides": []},
    }


percent = {"defaults": {"unit": "percentunit", "min": 0, "max": 1, "thresholds": {"mode": "absolute", "steps": [
    {"color": "green", "value": None}, {"color": "orange", "value": 0.8}, {"color": "red", "value": 0.9}]}}, "overrides": []}

panels = [
    panel(1, "Object stores: used of maximum size", "bargauge", 0, 17, 12, 9,
          [{"expr": "max by (region, name) (civo_objectstore_used_bytes / civo_objectstore_max_size_bytes)", "legendFormat": "{{name}}", "instant": True}],
          fieldConfig=percent, options={"orientation": "horizontal", "displayMode": "gradient"}),
    panel(2, "Object stores: used over time", "timeseries", 12, 40, 12, 7,
          [{"expr": "civo_objectstore_used_bytes", "legendFormat": "{{name}}"}],
          fieldConfig={"defaults": {"unit": "bytes"}, "overrides": []}),
    panel(3, "Unattached volumes", "table", 0, 26, 12, 8,
          **table('civo_volume_info * on (region, id) group_left civo_volume_size_bytes and on (region, id) civo_volume_attached == 0',
                  {"Value": "size"}, hide=("instance_id",)),
          fieldConfig={"defaults": {"unit": "bytes"}, "overrides": []}),
    panel(4, "Volumes: size attached vs. unattached", "piechart", 12, 26, 12, 8,
          [{"expr": "sum(civo_volume_size_bytes and on (region, id) (civo_volume_attached == 0))", "legendFormat": "unattached"},
           {"expr": "sum(civo_volume_size_bytes and on (region, id) (civo_volume_attached == 1))", "legendFormat": "attached"}],
          fieldConfig={"defaults": {"unit": "bytes"}, "overrides": []}),
    panel(10, "Unused: empty object stores and load balancers without backends", "table", 0, 54, 24, 7,
          **table('label_replace(civo_objectstore_objects == 0, "kind", "object store", "", "")'
                  ' or label_replace(civo_loadbalancer_backends == 0, "kind", "load balancer", "", "")',
                  {"Value": "objects / backends"}, hide=("id",))),
    panel(11, "Cost: this month vs. the same days last month, net and gross (needs charges.enabled)", "table",
          0, 0, 12, 8, **net_gross("period", 'civo_charge_cost'),
          description="current: this month so far. previous_to_date: the same days of last month. previous: last month "
                      "in full. Gross adds civo_charge_tax_rate (charges.taxRate)."),
    panel(12, "Cost by charge code, this month, net and gross", "table", 12, 0, 12, 8,
          **net_gross("code", 'civo_charge_cost{period="current"}')),
    panel(13, "Cost per month by charge code, net", "barchart", 0, 8, 24, 9,
          [{"expr": "max by (month, code) (civo_charge_month_cost)", "format": "table", "instant": True}],
          transformations=[
              {"id": "groupingToMatrix", "options": {"rowField": "month", "columnField": "code", "valueField": "Value"}},
              {"id": "sortBy", "options": {"sort": [{"field": "month\\code"}]}},
          ],
          fieldConfig={"defaults": {"decimals": 0}, "overrides": []},
          options={"stacking": "normal", "xField": "month\\code", "legend": {"displayMode": "list", "placement": "right"}},
          description="Today's prices, Civo's list prices or charges.prices, applied to every month."),
    panel(5, "Kubernetes clusters", "table", 0, 34, 24, 6,
          **table("civo_kubernetes_cluster_info * on (region, name) group_left (to) civo_kubernetes_cluster_upgrade_available",
                  {"Value": "upgrade available", "to": "upgrade to"})),
    panel(6, "Nodes not active", "table", 0, 40, 12, 7,
          **table('civo_kubernetes_node_info{status!="ACTIVE"}', {}, hide=("Value",))),
    panel(7, "Account quota: usage of limit", "bargauge", 12, 17, 12, 9,
          [{"expr": "max by (resource) (civo_quota_usage / (civo_quota_limit > 0))", "legendFormat": "{{resource}}", "instant": True}],
          fieldConfig=percent, options={"orientation": "horizontal", "displayMode": "gradient"},
          description="Civo's account limits. objectstore_gb counts the maximum sizes of all object stores, not the bytes in them."),
    panel(8, "DNS records by domain", "table", 0, 47, 12, 7,
          **table("civo_dns_records", {"Value": "records"})),
    panel(9, "Exporter: last successful read", "table", 12, 47, 12, 7,
          **table("time() - civo_exporter_last_success_timestamp_seconds", {"Value": "age"}),
          fieldConfig={"defaults": {"unit": "s"}, "overrides": []}),
]

dashboard = {
    "title": "Civo",
    "uid": "civo-exporter",
    "tags": ["civo"],
    "schemaVersion": 39,
    "time": {"from": "now-7d", "to": "now"},
    "refresh": "5m",
    "templating": {"list": [{"name": "datasource", "type": "datasource", "query": "prometheus", "label": "Data source"}]},
    "panels": panels,
}

out = Path(__file__).resolve().parent.parent / "chart" / "dashboards" / "civo.json"
out.write_text(json.dumps(dashboard, indent=2) + "\n")
