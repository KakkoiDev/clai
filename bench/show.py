#!/usr/bin/env python3
"""Print a run's transcript compactly: each Bash command, its exit, output head, then the answer.

Usage: bench/show.py RUN_DIR [--chars N]
"""

import json
import sys
from pathlib import Path

d = Path(sys.argv[1])
n = int(sys.argv[3]) if len(sys.argv) > 3 and sys.argv[2] == "--chars" else 300
row = json.loads((d / "row.json").read_text())
print(f"# {row['run_id']} ok={row['ok']} reason={row['reason']} unintended={row['unintended']}")
for c in json.loads((d / "calls.json").read_text()):
    print(f"$ {c['command']}")
    print("  " + ("ERR " if c["is_error"] else "") + c["output"][:n].replace("\n", "\n  "))
print("--- answer\n" + (d / "answer.txt").read_text())
