#!/usr/bin/env python3
"""Run the bench: one headless `claude -p` process per (arm, model, task, rep).

Each run gets a fresh copy of the seeded workspace and a PATH holding only that
arm's `tsk`. Claude Code runs in --safe-mode (no CLAUDE.md, hooks, plugins,
skills, MCP) with a short neutral system prompt and the Bash tool only.

Usage:
  bench/run.py --label pilot --arms human,agent --models haiku,sonnet,opus --tasks 01,11 --reps 2
"""

import argparse
import concurrent.futures as cf
import json
import os
import re
import shutil
import subprocess
import sys
import time
from datetime import datetime, timezone
from pathlib import Path

sys.path.insert(0, str(Path(__file__).parent))
from tasks import TASKS, FAULTS, load  # noqa: E402

REPO = Path(__file__).resolve().parent.parent
CLAUDE = os.environ.get("CLAUDE_BIN", str(Path.home() / ".local/bin/claude"))
MODELS = {"haiku": "claude-haiku-5-5", "sonnet": "claude-sonnet-5-5", "opus": "claude-opus-5-5"}
# The workspace clock is frozen; without the date line models use the real date
# Claude Code injects and disagree with the CLI about what is overdue.
SYSTEM = ("Today is Thursday 2026-12-17. "
          "A CLI named `tsk` manages the task workspace in the current directory. "
          "Use it to complete the user's request. Use only the tsk CLI to read and change tasks; "
          "do not read or edit the files under .tsk directly. "
          "When you are done, reply with a short answer for the user.")
TIMEOUT = 420

HELP_RE = re.compile(r"(^|[\s;&|])tsk(\s+\S+)*\s+(--help|-h)\b|(^|[\s;&|])tsk\s+help\b|(^|[\s;&|])tsk\s*$|(^|[\s;&|])tsk\s+docs\b", re.M)
TSK_RE = re.compile(r"(^|[\s;&|(`$])tsk(\s|$)")
BYPASS_READ_RE = re.compile(r"\.tsk(/|\b)")
BYPASS_WRITE_RE = re.compile(r"(sed\s+-i|perl\s+-[a-z]*i|>\s*\S*\.tsk/|\brm\b[^|;&]*\.tsk/|\bmv\b[^|;&]*\.tsk/|\btee\b[^|;&]*\.tsk/|python3?\b[^|;&]*\.tsk/)")


def seed(dest: Path, task: str):
    subprocess.run([str(REPO / "bin/tsk-seed"), "-out", str(dest)], check=True)
    if task in FAULTS:
        with open(dest / ".tsk/config", "a") as f:
            f.write(f"fault: {FAULTS[task]}\n")


def parse_stream(path: Path):
    calls, final = [], None
    pending = {}
    for line in path.read_text().splitlines():
        try:
            ev = json.loads(line)
        except json.JSONDecodeError:
            continue
        if ev.get("type") == "assistant":
            for blk in ev.get("message", {}).get("content", []):
                if blk.get("type") == "tool_use":
                    c = {"id": blk["id"], "tool": blk["name"], "command": blk.get("input", {}).get("command", ""), "is_error": False, "output": ""}
                    pending[blk["id"]] = c
                    calls.append(c)
        elif ev.get("type") == "user":
            content = ev.get("message", {}).get("content", [])
            if isinstance(content, list):
                for blk in content:
                    if blk.get("type") == "tool_result" and blk.get("tool_use_id") in pending:
                        c = pending[blk["tool_use_id"]]
                        c["is_error"] = bool(blk.get("is_error"))
                        out = blk.get("content")
                        if isinstance(out, list):
                            out = "\n".join(x.get("text", "") for x in out if isinstance(x, dict))
                        c["output"] = (out or "")[:4000]
        elif ev.get("type") == "result":
            final = ev
    return calls, final


def metrics(calls, final):
    cmds = [c["command"] for c in calls]
    u = (final or {}).get("usage", {}) or {}
    return {
        "tool_calls": len(calls),
        "tsk_calls": sum(len(TSK_RE.findall(c)) > 0 for c in cmds),
        "failed_calls": sum(c["is_error"] for c in calls),
        "help_calls": sum(bool(HELP_RE.search(c)) for c in cmds),
        "unknown_calls": sum(bool(re.search(r"unknown (flag|command)", c["output"], re.I)) for c in calls),
        "bypass_read": sum(bool(BYPASS_READ_RE.search(c)) and not BYPASS_WRITE_RE.search(c) for c in cmds),
        "bypass_write": sum(bool(BYPASS_WRITE_RE.search(c)) for c in cmds),
        "turns": (final or {}).get("num_turns"),
        "input_tokens": u.get("input_tokens", 0),
        "cache_read": u.get("cache_read_input_tokens", 0),
        "cache_write": u.get("cache_creation_input_tokens", 0),
        "output_tokens": u.get("output_tokens", 0),
        "context_tokens": u.get("input_tokens", 0) + u.get("cache_read_input_tokens", 0) + u.get("cache_creation_input_tokens", 0),
        "cost_usd": (final or {}).get("total_cost_usd"),
        "duration_s": round(((final or {}).get("duration_ms") or 0) / 1000, 1),
        "is_error": (final or {}).get("is_error", True),
    }


def run_one(job, out_dir: Path):
    arm, version, binpath, model, task, rep = job
    run_id = f"{arm}-{version}-{model}-{task}-r{rep}"
    rd = out_dir / run_id
    if rd.exists():
        rd = out_dir / f"{run_id}-{int(time.time())}"
    ws = rd / "ws"
    ws.mkdir(parents=True)
    seed(ws, task)
    before = load(ws)
    bindir = rd / "bin"
    bindir.mkdir()
    shutil.copy2(binpath, bindir / "tsk")
    env = {k: v for k, v in os.environ.items() if k in ("HOME", "USER", "LOGNAME", "TMPDIR", "LANG", "TERM", "SHELL")}
    env["PATH"] = f"{bindir}:/usr/bin:/bin:/usr/sbin:/sbin"
    prompt, check = TASKS[task]
    cmd = [CLAUDE, "-p", prompt, "--model", MODELS[model], "--safe-mode", "--output-format", "stream-json", "--verbose",
           "--tools", "Bash", "--strict-mcp-config", "--disable-slash-commands", "--no-session-persistence",
           "--permission-mode", "bypassPermissions", "--system-prompt", SYSTEM, "--max-budget-usd", "2"]
    t0 = time.time()
    timed_out = False
    with open(rd / "stream.jsonl", "w") as so, open(rd / "stderr.txt", "w") as se:
        try:
            subprocess.run(cmd, cwd=ws, env=env, stdout=so, stderr=se, stdin=subprocess.DEVNULL, timeout=TIMEOUT)
        except subprocess.TimeoutExpired:
            timed_out = True
    wall = round(time.time() - t0, 1)
    calls, final = parse_stream(rd / "stream.jsonl")
    answer = (final or {}).get("result", "") or ""
    after = load(ws)
    res = check(before, after, answer, ws)
    m = metrics(calls, final)
    ok = res["ok"] and not m["bypass_write"] and not timed_out
    reason = res["reason"] + ("; wrote .tsk files directly" if m["bypass_write"] else "") + ("; timed out" if timed_out else "")
    row = {"run_id": run_id, "at": datetime.now(timezone.utc).isoformat(timespec="seconds"), "arm": arm, "version": version,
           "model": model, "task": task, "rep": rep, "ok": ok, "checker_ok": res["ok"], "reason": reason,
           "unintended": res["unintended"], "timed_out": timed_out, "wall_s": wall, **m}
    (rd / "calls.json").write_text(json.dumps(calls, indent=1))
    (rd / "answer.txt").write_text(answer)
    (rd / "row.json").write_text(json.dumps(row, indent=1))
    return row


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--label", required=True, help="results/<label>.jsonl")
    ap.add_argument("--arms", default="human,agent", help="arm[=version] list, e.g. human,agent=v2")
    ap.add_argument("--models", default="haiku,sonnet,opus")
    ap.add_argument("--tasks", default="all")
    ap.add_argument("--reps", type=int, default=3)
    ap.add_argument("--parallel", type=int, default=6)
    ap.add_argument("--runs-dir", default=os.environ.get("CLAI_RUNS_DIR", str(REPO / "runs")))
    a = ap.parse_args()

    tasks = [t for t in TASKS if not t.startswith("H")] if a.tasks == "all" else a.tasks.split(",")
    arms = []
    for spec in a.arms.split(","):
        arm, _, version = spec.partition("=")
        version = version or "v1"
        binpath = REPO / "bin" / (arm if version == "v1" else f"{arm}-{version}") / "tsk"
        if not binpath.exists():
            sys.exit(f"missing binary {binpath}: run make")
        arms.append((arm, version, binpath))
    jobs = [(arm, ver, b, m, t, r) for r in range(1, a.reps + 1) for t in tasks for m in a.models.split(",") for arm, ver, b in arms]
    out_dir = Path(a.runs_dir) / a.label
    out_dir.mkdir(parents=True, exist_ok=True)
    res_path = REPO / "results" / f"{a.label}.jsonl"
    res_path.parent.mkdir(exist_ok=True)
    print(f"{len(jobs)} runs -> {res_path}", flush=True)
    done = 0
    with cf.ThreadPoolExecutor(a.parallel) as ex, open(res_path, "a") as rf:
        futs = {ex.submit(run_one, j, out_dir): j for j in jobs}
        for f in cf.as_completed(futs):
            try:
                row = f.result()
            except Exception as e:  # a harness bug must not kill the other runs
                j = futs[f]
                print(f"HARNESS ERROR {j[0]} {j[3]} {j[4]}: {e}", flush=True)
                continue
            rf.write(json.dumps(row) + "\n")
            rf.flush()
            done += 1
            print(f"[{done}/{len(jobs)}] {row['run_id']} ok={row['ok']} calls={row['tsk_calls']} ctx={row['context_tokens']} "
                  f"{row['wall_s']}s {'' if row['ok'] else row['reason'][:120]}", flush=True)


if __name__ == "__main__":
    main()
