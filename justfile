#!/usr/bin/env just --justfile

# Show all available commands
@default:
    just --list

image_name := "civo-exporter"

# Everything CI checks before a release
check: hooks test chart-test dashboard-check

# Pre-commit hooks on all files
hooks:
    prek run --all-files

# Format check, vet and unit tests
test:
    #!/usr/bin/env bash
    set -euo pipefail
    unformatted=$(gofmt -l .)
    if [ -n "$unformatted" ]; then echo "needs gofmt:"; echo "$unformatted"; exit 1; fi
    go vet ./...
    go test -race ./...

# Build the binary into dist/
build:
    CGO_ENABLED=0 go build -trimpath -o dist/civo-exporter .

# Run against the account of CIVO_TOKEN
run *args: build
    dist/civo-exporter {{args}}

# Lint the chart and render it with every optional part on
chart-test:
    helm lint chart --set token=lint
    helm template t chart --set token=x --set serviceMonitor.enabled=true --set prometheusRule.enabled=true --set dashboard.enabled=true > /dev/null
    helm template t chart --set token=x --set prometheusRule.enabled=true --set charges.enabled=true --set charges.prices.volume=0.001 > /dev/null

# Regenerate the Grafana dashboard from scripts/dashboard.py
dashboard:
    python3 scripts/dashboard.py

# Fail when the committed dashboard is not what the script writes
dashboard-check: dashboard
    git diff --exit-code chart/dashboards/civo.json

# Build the image and check it starts and refuses to run without a token
image-test:
    #!/usr/bin/env bash
    set -euo pipefail
    docker build -t {{image_name}}:test .
    docker run --rm {{image_name}}:test --version
    if docker run --rm {{image_name}}:test 2>/dev/null; then echo "started without CIVO_TOKEN"; exit 1; fi
