#!/bin/sh
# Generates synthetic Office inputs inside a temporary Codex sandbox.
set -eu
cd "$(dirname "$0")/.."
lab=$(mktemp -d "$PWD/.build/lab.XXXXXX")
cp .build/check.test "$lab/"
python3 bridge/office_cases/live.py "$lab" --init
python3 bridge/office_cases/runner.py "$lab/lab"
python3 - "$lab" <<'PY'
from pathlib import Path
import json, sys
base = Path(sys.argv[1])
cases = list((base / "cases").glob("*.json"))
assert len(cases) == 32
for path in cases:
    sample = base / "lab/work/samples" / json.loads(path.read_text())["file"]
    assert sample.is_file(), sample.name
print("32/32 synthetic cases have inputs. Lab directory:", base)
PY
