#!/usr/bin/env bash
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "${work}"' EXIT

python3 "${root}/scripts/generate-sbom.py" \
  "${root}/precono.go" "${root}/go.mod" "${work}/one.json" >/dev/null
python3 "${root}/scripts/generate-sbom.py" \
  "${root}/precono.go" "${root}/go.mod" "${work}/two.json" >/dev/null
cmp -s "${work}/one.json" "${work}/two.json" || {
  echo "precono-go-sbom-test: output is not deterministic" >&2
  exit 1
}
python3 - "${work}/one.json" <<'PY'
import json
import sys

document = json.load(open(sys.argv[1], encoding="utf-8"))
assert document["bomFormat"] == "CycloneDX"
assert document["specVersion"] == "1.5"
component = document["metadata"]["component"]
assert component["name"] == "github.com/precono/precono-go"
assert component["purl"].startswith("pkg:golang/github.com/precono/precono-go@v")
assert document["dependencies"][0]["ref"] == component["bom-ref"]
print("precono-go-sbom-test: OK")
PY
