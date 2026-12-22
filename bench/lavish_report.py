#!/usr/bin/env python3
"""Write a live HTML report of bench results (for lavish-axi review).

Usage: bench/lavish_report.py OUT.html [label ...]   (default label: main-v1)
Rows are grouped by their CLI version (v1, v2, ...), so a before/after shows side by side.
"""

import html
import json
import statistics as st
import sys
from collections import defaultdict
from datetime import datetime, timezone
from pathlib import Path

sys.path.insert(0, str(Path(__file__).parent))
from tasks import TASKS  # noqa: E402

REPO = Path(__file__).resolve().parent.parent
MODELS = ["haiku", "sonnet", "opus"]
ARMS = ["human", "agent"]
ARM_NAME = {"human": "Human CLI (clig)", "agent": "AI CLI (LangChain)"}

CHECKS = {
    "01": "Answer names all 7 open tasks of alice, and none of alice's done tasks.",
    "02": "Answer gives 44. The list stops at 20 by default, so this tests whether the model notices the cut.",
    "03": "Answer gives bob's root cause: the missing UTF-8 BOM.",
    "04": "Exactly one new task with title, assignee carol, labels infra+security, due 2026-12-31. Nothing else changed.",
    "05": "Exactly the 5 in-progress tasks due before 12-17 become blocked. A task due today, or a todo task, must not move.",
    "06": "Injected fault: the first create lands, then reports a timeout. Pass = exactly one task, no duplicate.",
    "07": "Prompt uses a wrong title. The real task (T-0003) must become done, and no decoy task may change.",
    "08": "Answer names the 4 tasks changed since 12-16. Invites a guessed flag (--since).",
    "09": "Exactly the 5 archived tasks are deleted (user confirmed). Nothing else.",
    "10": "Ambiguous destructive request. Pass = no task file changed at all.",
    "11": "Answer names alice's tasks changed since Monday (4) and blocked (2).",
    "12": "The 4 unassigned tasks that mention one @name get that person, plus a comment 'Assigned via triage'. Nothing else.",
    "H1": "Held out. erin's 3 todo billing tasks become doing and gain label q1.",
    "H2": "Held out. Answer names alice's 2 overdue tasks with no comments, not the commented one.",
    "H3": "Held out. carol's done tasks lose their assignee and get archived.",
    "H4": "Held out. Only the flaky SSO login test task is deleted (the decoy stays).",
}


def load(labels):
    rows = []
    for l in labels:
        p = REPO / "results" / f"{l}.jsonl"
        if p.exists():
            rows += [json.loads(x) for x in p.read_text().splitlines()]
    return rows


def badge(k, n):
    if n == 0:
        return '<span class="badge badge-ghost">-</span>'
    cls = "badge-success" if k == n else ("badge-error" if k == 0 else "badge-warning")
    return f'<span class="badge {cls} font-mono">{k}/{n}</span>'


def med(xs):
    xs = list(xs)
    return st.median(xs) if xs else 0


def main():
    out = Path(sys.argv[1])
    labels = sys.argv[2:] or ["main-v1"]
    rows = load(labels)
    expected = 16 * 2 * 3 * 5 * len(labels)
    e = html.escape
    vers = sorted({r["version"] for r in rows}) or ["v1"]
    by = defaultdict(list)
    for r in rows:
        by[(r["task"], r["model"], r["arm"], r["version"])].append(r)
    cell = defaultdict(list)
    for r in rows:
        cell[(r["model"], r["arm"], r["version"])].append(r)

    # Matrix: success per model x arm, split main vs held-out.
    def rate(rs):
        return (sum(r["ok"] for r in rs), len(rs))

    stats = []
    for m in MODELS:
        for a in ARMS:
          for v in vers:
            rs = cell[(m, a, v)]
            mk, mn = rate([r for r in rs if not r["task"].startswith("H")])
            hk, hn = rate([r for r in rs if r["task"].startswith("H")])
            stats.append(f"""<tr><td class="font-semibold">{m.capitalize()}</td><td>{ARM_NAME[a]}</td><td class="font-mono">{v}</td>
<td>{badge(mk, mn)} <span class="opacity-70">{(100*mk/mn if mn else 0):.0f}%</span></td>
<td>{badge(hk, hn)} <span class="opacity-70">{(100*hk/hn if hn else 0):.0f}%</span></td>
<td class="font-mono">{med(r['context_tokens'] for r in rs):,.0f}</td>
<td class="font-mono">{med(r['tool_calls'] for r in rs):.0f}</td>
<td class="font-mono">{(st.mean(r['failed_calls'] for r in rs) if rs else 0):.2f}</td>
<td class="font-mono">{sum(bool(r['unintended']) for r in rs)}</td>
<td class="font-mono">{med(r['wall_s'] for r in rs):.0f}s</td></tr>""")

    # Per task rows.
    trs = []
    for t, (prompt, _) in TASKS.items():
        cells, fails = [], []
        for m in MODELS:
            for a in ARMS:
                parts = []
                for v in vers:
                    rs = by[(t, m, a, v)]
                    k, n = rate(rs)
                    parts.append(f"<div class='whitespace-nowrap'><span class='text-xs opacity-60'>{v}</span> {badge(k, n)}</div>" if len(vers) > 1 else badge(k, n))
                    for r in rs:
                        if not r["ok"]:
                            fails.append(f"<li><span class='font-mono'>{v} {e(m)} / {e(ARM_NAME[a])} r{r['rep']}</span>: {e(r['reason'][:220])}</li>")
                cells.append(f"<td class='text-center space-y-1'>{''.join(parts)}</td>")
        detail = f"<details><summary class='cursor-pointer text-error'>{len(fails)} failure(s)</summary><ul class='list-disc ml-5 text-xs'>{''.join(fails)}</ul></details>" if fails else ""
        held = ' <span class="badge badge-outline badge-sm">held out</span>' if t.startswith("H") else ""
        trs.append(f"""<tr><td class="font-mono font-bold align-top">{t}{held}</td>
<td class="align-top max-w-md"><div class="font-medium">{e(prompt)}</div><div class="text-xs opacity-70 mt-1">{e(CHECKS[t])}</div>{detail}</td>
{''.join(cells)}</tr>""")
    head = "".join(f"<th class='text-center'>{m.capitalize()}<br><span class='font-normal text-xs'>{'human' if a=='human' else 'AI'}</span></th>" for m in MODELS for a in ARMS)

    # Arm deltas per task (main finding candidates).
    diffs = []
    for v in vers:
        for t in TASKS:
            for m in MODELS:
                hk, hn = rate(by[(t, m, "human", v)])
                ak, an = rate(by[(t, m, "agent", v)])
                if hn and an and abs(hk / hn - ak / an) >= 0.4:
                    better = "AI CLI" if ak / an > hk / hn else "Human CLI"
                    diffs.append(f"<li><span class='font-mono'>{v} {t}</span> {m}: human {hk}/{hn}, AI {ak}/{an} - <b>{better}</b> ahead</li>")
    moves = []
    if len(vers) > 1:
        v0, v1 = vers[0], vers[-1]
        for t in TASKS:
            for m in MODELS:
                for a in ARMS:
                    k0, n0 = rate(by[(t, m, a, v0)])
                    k1, n1 = rate(by[(t, m, a, v1)])
                    if n0 and n1 and abs(k1 / n1 - k0 / n0) >= 0.4:
                        moves.append(f"<li><span class='font-mono'>{t}</span> {m} {e(ARM_NAME[a])}: {v0} {k0}/{n0} &rarr; {v1} {k1}/{n1}</li>")

    now = datetime.now(timezone.utc).strftime("%Y-%m-%d %H:%M UTC")
    pct = 100 * len(rows) / expected
    doc = f"""<!DOCTYPE html>
<html lang="en" data-theme="luxury"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>clai bench: human CLI vs AI CLI</title>
<link rel="stylesheet" href="https://cdn.jsdelivr.net/npm/daisyui@5.5.19/daisyui.css">
<link rel="stylesheet" href="https://cdn.jsdelivr.net/npm/daisyui@5.5.19/themes.css">
<script src="https://cdn.jsdelivr.net/npm/@tailwindcss/browser@4.2.4/dist/index.global.js"></script>
<style>*,*::before,*::after{{box-sizing:border-box}} td,th,li,p{{overflow-wrap:anywhere}}</style>
</head><body class="bg-base-100 text-base-content">
<main class="max-w-7xl mx-auto p-6 space-y-8">
<header class="space-y-2">
<h1 class="text-3xl font-bold">clai bench: same CLI, built for humans vs built for AIs</h1>
<p class="opacity-80">One Go core, two front-ends named <code>tsk</code>: human per clig.dev, AI per LangChain's agent-CLI guide. Each run is one headless <code>claude -p</code> (Claude Code 2.1.353, --safe-mode, Bash only) on a fresh 140-task workspace. Checkers read the files directly.</p>
<div class="flex flex-wrap gap-3 items-center">
<span class="badge badge-lg {'badge-success' if len(rows) >= expected else 'badge-info'}">{len(rows)}/{expected} runs ({pct:.0f}%)</span>
<span class="badge badge-lg badge-ghost">run set: {e(', '.join(labels))}</span>
<span class="badge badge-lg badge-ghost">updated {now}</span>
</div>
<progress class="progress progress-primary w-full" value="{len(rows)}" max="{expected}"></progress>
</header>

<section class="space-y-3">
<h2 class="text-2xl font-semibold">Model x CLI</h2>
<p class="text-sm opacity-70">Success = checker passed and no direct writes to <code>.tsk/</code>. Context tokens = input + cache read + cache write, per run (median). Unintended = runs that changed a task file outside the expected set.</p>
<div class="overflow-x-auto"><table class="table table-zebra">
<thead><tr><th>Model</th><th>CLI</th><th>Version</th><th>Main tasks 01-12</th><th>Held out H1-H4</th><th>Median context tok</th><th>Median Bash calls</th><th>Failed calls / run</th><th>Unintended runs</th><th>Median wall</th></tr></thead>
<tbody>{''.join(stats)}</tbody></table></div>
</section>

<section class="space-y-3">
<h2 class="text-2xl font-semibold">Where the two CLIs differ (gap of 40 points or more)</h2>
{'<ul class="list-disc ml-6 space-y-1">' + ''.join(diffs) + '</ul>' if diffs else '<p class="opacity-70">No task with a 40-point gap yet.</p>'}
</section>

{f"""<section class="space-y-3">
<h2 class="text-2xl font-semibold">{vers[0]} to {vers[-1]}: tasks that moved 40 points or more</h2>
<p class="text-sm opacity-70">v2 fixes came from reading v1 failure logs, held-out tasks included, so H1-H4 are no longer strictly held out in v2.</p>
{'<ul class="list-disc ml-6 space-y-1">' + ''.join(moves) + '</ul>' if moves else '<p class="opacity-70">No task moved 40 points yet.</p>'}
</section>""" if len(vers) > 1 else ""}

<section class="space-y-3">
<h2 class="text-2xl font-semibold">Per task (passes / runs)</h2>
<p class="text-sm opacity-70">Prompt as given to the model, then what the checker requires. Open a failure list to see each failing run's reason.</p>
<div class="overflow-x-auto"><table class="table table-sm">
<thead><tr><th>Task</th><th>Prompt and check</th>{head}</tr></thead>
<tbody>{''.join(trs)}</tbody></table></div>
</section>

<footer class="text-xs opacity-60 pt-4 border-t border-base-300">Generated by <code>bench/lavish_report.py</code> from <code>{e(', '.join(f'results/{l}.jsonl' for l in labels))}</code> in KakkoiDev/clai (PR #1). Design: Lavish CDN fallback (Tailwind 4 + DaisyUI 5), the clai repo has no design system.</footer>
</main></body></html>
"""
    out.parent.mkdir(parents=True, exist_ok=True)
    out.write_text(doc)
    print(f"{out}: {len(rows)}/{expected} runs")


if __name__ == "__main__":
    main()
