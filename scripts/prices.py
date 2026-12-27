#!/usr/bin/env python3
"""Write Civo's list prices per region and charge code to internal/collector/prices.json.

civo.com/pricing embeds one price table per region (keyed lon1, fra1, ...) as JSON. Its size IDs are the codes
/v2/charges reports (kube-node-g4s.kube.medium, instance-g4s.small, ...), and volumes, object stores and load
balancers appear under their own names. Prices are per hour, or per GB-hour for sized charges.
"""
import json
import re
import sys
import urllib.request
from pathlib import Path

SERVICES = {"Volumes": "volume", "Object Store": "objectstore", "Load Balancers": "loadbalancer"}
OUT = Path(__file__).resolve().parent.parent / "internal" / "collector" / "prices.json"


def parse(page):
    page = page.replace('\\"', '"')
    marks = [(m.start(), m.group(1)) for m in re.finditer(r'"key":"([a-z]{3}[0-9])"', page)]
    tables = {}
    for i, (start, region) in enumerate(marks):
        segment = page[start:marks[i + 1][0] if i + 1 < len(marks) else len(page)]
        prices = {code: float(p) for code, p in re.findall(r'\{"id":"([a-z0-9.+-]+)"[^{}]*?"hourly":([0-9.]+)', segment)}
        for name, code in SERVICES.items():
            m = re.search(r'"name":"' + re.escape(name) + r'"[^{}]{0,200}?"(?:hourly|price)":"?([0-9.]+)', segment)
            if m:
                prices[code] = float(m.group(1))
        tables[region] = dict(sorted(prices.items()))
    return tables


def main():
    req = urllib.request.Request("https://www.civo.com/pricing", headers={"User-Agent": "civo-exporter"})
    with urllib.request.urlopen(req, timeout=60) as resp:
        tables = parse(resp.read().decode())
    broken = {r: t for r, t in tables.items() if len(t) < 20 or not set(SERVICES.values()) <= set(t)}
    if not tables or broken:
        sys.exit(f"civo.com/pricing changed shape: regions {sorted(tables)}, incomplete {sorted(broken)}")
    OUT.write_text(json.dumps(dict(sorted(tables.items())), indent=2) + "\n")
    print(f"wrote prices for {', '.join(sorted(tables))} to {OUT.name}")


if __name__ == "__main__":
    main()
