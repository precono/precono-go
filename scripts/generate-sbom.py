#!/usr/bin/env python3
"""Generate a deterministic CycloneDX 1.5 SBOM for the precono-go module."""

from __future__ import annotations

import json
import re
import sys
from pathlib import Path


def main() -> int:
    if len(sys.argv) != 4:
        print(
            "usage: generate-sbom.py <precono.go> <go.mod> <output.json>",
            file=sys.stderr,
        )
        return 2
    source = Path(sys.argv[1]).read_text(encoding="utf-8")
    gomod = Path(sys.argv[2]).read_text(encoding="utf-8")
    module_match = re.search(r"^module\s+(\S+)", gomod, re.M)
    version_match = re.search(r'^const Version\s*=\s*"([^"]+)"', source, re.M)
    if not module_match or not version_match:
        print("error: could not read module or Version", file=sys.stderr)
        return 1
    module = module_match.group(1)
    version = version_match.group(1)
    purl = f"pkg:golang/{module}@v{version}"
    document = {
        "bomFormat": "CycloneDX",
        "specVersion": "1.5",
        "version": 1,
        "metadata": {
            "tools": {
                "components": [
                    {
                        "type": "application",
                        "name": "precono-sbom-generator",
                        "version": "1.0.0",
                    }
                ]
            },
            "component": {
                "type": "application",
                "bom-ref": purl,
                "name": module,
                "version": version,
                "purl": purl,
                "licenses": [{"license": {"id": "MIT"}}],
            },
        },
        "components": [],
        "dependencies": [{"ref": purl, "dependsOn": []}],
    }
    Path(sys.argv[3]).write_text(
        json.dumps(document, indent=2, sort_keys=True) + "\n", encoding="utf-8"
    )
    print(f"wrote {sys.argv[3]} ({purl})")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
