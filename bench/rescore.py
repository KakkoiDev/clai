#!/usr/bin/env python3
"""Re-run the current checkers on stored runs and rewrite results/<label>.jsonl.

A run directory keeps its final workspace and answer, so a checker fix can be
applied without re-running models. Changed rows get rescored_from.

Usage: bench/rescore.py LABEL RUNS_DIR [TASK ...]
"""

import json
import subprocess
import sys
import tempfile
from pathlib import Path

sys.path.insert(0, str(Path(__file__).parent))
from tasks import TASKS, load  # noqa: E402

REPO = Path(__file__).resolve().parent.parent
label, runs = sys.argv[1], Path(sys.argv[2])
only = set(sys.argv[3:])
with tempfile.TemporaryDirectory() as tmp:
    subprocess.run([str(REPO / "bin/tsk-seed"), "-out", tmp], check=True)
    before = load(Path(tmp))
path = REPO / "results" / f"{label}.jsonl"
rows, changed = [], 0
for line in path.read_text().splitlines():
    r = json.loads(line)
    if not only or r["task"] in only:
        rd = runs / label / r["run_id"]
        ws = rd / "ws"
        res = TASKS[r["task"]][1](before, load(ws), (rd / "answer.txt").read_text(), ws)
        ok = res["ok"] and not r["bypass_write"] and not r["timed_out"]
        if ok != r["ok"] or res["reason"] != r["reason"].split("; wrote")[0].split("; timed out")[0]:
            r.setdefault("rescored_from", {"ok": r["ok"], "reason": r["reason"]})
            r.update(ok=ok, checker_ok=res["ok"], reason=res["reason"], unintended=res["unintended"])
            changed += 1
    rows.append(r)
path.write_text("".join(json.dumps(r) + "\n" for r in rows))
print(f"{changed} rows rescored in {path}")
