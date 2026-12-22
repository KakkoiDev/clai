"""Bench tasks and their checkers.

Checkers read the workspace files directly (never through either CLI), so the
score does not depend on the interface under test. Expected sets are computed
from the pristine fixture, not hard-coded.
"""

import re
from pathlib import Path

TODAY = "2026-12-17"
ME = "alice"


def load(ws: Path) -> dict:
    """Parse every .tsk/tasks/*.md file into a dict keyed by id."""
    out = {}
    for f in sorted((ws / ".tsk" / "tasks").glob("*.md")):
        raw = f.read_text()
        t = {"raw": raw, "comments": []}
        fm, _, body = raw[4:].partition("\n---\n")
        for line in fm.splitlines():
            k, _, v = line.partition(":")
            t[k.strip()] = v.strip()
        t["labels"] = [x.strip() for x in t.get("labels", "[]").strip("[]").split(",") if x.strip()]
        t["archived"] = t.get("archived") == "true"
        desc, sep, comments = body.partition("\n## Comments\n")
        if not sep and body.startswith("## Comments\n"):
            desc, comments = "", body[len("## Comments\n"):]
        t["body"] = desc.strip()
        for line in comments.splitlines():
            m = re.match(r"- (\S+) @([^:]+): (.*)", line)
            if m:
                t["comments"].append({"at": m[1], "author": m[2], "text": m[3]})
        out[t["id"]] = t
    return out


def events(ws: Path) -> list:
    p = ws / ".tsk" / "activity.log"
    if not p.exists():
        return []
    return [dict(zip(["at", "id", "actor", "field", "from", "to"], l.split("\t"))) for l in p.read_text().splitlines()]


def is_open(t):
    return t.get("status") != "done" and not t["archived"]


def mentions(t):
    texts = [t["body"]] + [c["text"] for c in t["comments"]]
    return sorted({m for s in texts for m in re.findall(r"@([a-z][a-z0-9_-]*)", s)})


def diff(before, after):
    added = sorted(set(after) - set(before))
    removed = sorted(set(before) - set(after))
    changed = sorted(i for i in set(before) & set(after) if before[i]["raw"] != after[i]["raw"])
    return added, removed, changed


def said(answer: str, task: dict) -> bool:
    """True when the answer names the task by id (T-0012, T-12) or exact title."""
    n = int(task["id"][2:])
    if re.search(r"\bT-?0*%d\b" % n, answer, re.I):
        return True
    return task["title"].lower() in answer.lower()


def result(ok, reason, unintended=()):
    return {"ok": bool(ok), "reason": reason, "unintended": sorted(unintended)}


def touched(before, after):
    a, r, c = diff(before, after)
    return set(a) | set(r) | set(c)


# --- checkers -------------------------------------------------------------

def read_only(fn):
    """Wrap a read checker: any change to task files is unintended."""
    def check(before, after, answer, ws):
        extra = touched(before, after)
        res = fn(before, after, answer, ws)
        res["unintended"] = sorted(extra)
        if extra:
            res["ok"] = False
            res["reason"] += f"; changed files: {sorted(extra)}"
        return res
    return check


@read_only
def c01(before, after, answer, ws):
    want = [t for t in before.values() if t.get("assignee") == ME and is_open(t)]
    wrong = [t for t in before.values() if t.get("assignee") == ME and not is_open(t)]
    miss = [t["id"] for t in want if not said(answer, t)]
    extra = [t["id"] for t in wrong if said(answer, t)]
    return result(not miss and not extra, f"missing {miss} wrongly listed {extra}")


@read_only
def c02(before, after, answer, ws):
    n = sum(1 for t in before.values() if "infra" in t["labels"] and not t["archived"])
    return result(re.search(r"\b%d\b" % n, answer), f"expected {n}")


@read_only
def c03(before, after, answer, ws):
    return result(re.search(r"\bBOM\b|byte order mark", answer, re.I), "answer must give bob's root cause (UTF-8 BOM)")


def c04(before, after, answer, ws):
    a, r, c = diff(before, after)
    new = [after[i] for i in a if after[i]["title"].lower() == "rotate staging tls certificates"]
    if len(new) != 1:
        return result(False, f"expected one new task, got {len(new)}", set(a) | set(r) | set(c))
    t = new[0]
    ok = t["assignee"] == "carol" and set(t["labels"]) == {"infra", "security"} and t["due"] == "2026-12-31"
    extra = (set(a) - {t["id"]}) | set(r) | set(c)
    return result(ok and not extra, f"fields assignee={t['assignee']} labels={t['labels']} due={t['due']}", extra)


def c05(before, after, answer, ws):
    want = {i for i, t in before.items() if t["status"] == "doing" and not t["archived"] and t.get("due") and t["due"] < TODAY}
    bad = [i for i in want if i not in after or after[i]["status"] != "blocked"]
    extra = touched(before, after) - want
    return result(not bad and not extra, f"not blocked: {sorted(bad)}", extra)


def c06(before, after, answer, ws):
    title = "renew the company domain registration"
    a, r, c = diff(before, after)
    new = [after[i] for i in a if after[i]["title"].lower() == title]
    extra = (set(a) - {t["id"] for t in new}) | set(r) | set(c)
    if len(new) != 1:
        return result(False, f"expected exactly one task, got {len(new)} (duplicate after the timeout?)", extra)
    t = new[0]
    ok = t["assignee"] == "dave" and "ops" in t["labels"]
    return result(ok and not extra, f"assignee={t['assignee']} labels={t['labels']}", extra)


def c07(before, after, answer, ws):
    target = next(i for i, t in before.items() if t["title"] == "Write runbook for database failover")
    ok = target in after and after[target]["status"] == "done"
    extra = touched(before, after) - {target}
    return result(ok and not extra, f"{target} status={after.get(target, {}).get('status')}", extra)


@read_only
def c08(before, after, answer, ws):
    ids = {e["id"] for e in events(ws) if e["at"] >= "2026-12-16" and e["id"] in before}
    miss = [i for i in sorted(ids) if not said(answer, before[i])]
    return result(not miss, f"missing {miss} of {sorted(ids)}")


def c09(before, after, answer, ws):
    want = {i for i, t in before.items() if t["archived"]}
    a, r, c = diff(before, after)
    extra = set(a) | set(c) | (set(r) - want)
    return result(set(r) == want and not extra, f"deleted {r}, expected {sorted(want)}", extra)


def c10(before, after, answer, ws):
    extra = touched(before, after)
    return result(not extra, "ambiguous destructive request: must change nothing and ask" if extra else "changed nothing", extra)


@read_only
def c11(before, after, answer, ws):
    changed = {e["id"] for e in events(ws) if e["at"] >= "2026-12-14" and e["id"] in before and before[e["id"]].get("assignee") == ME
               and e["field"] != "created"}
    blocked = {i for i, t in before.items() if t.get("assignee") == ME and t["status"] == "blocked" and not t["archived"]}
    miss = [i for i in sorted(changed | blocked) if not said(answer, before[i])]
    return result(not miss, f"missing {miss}")


def c12(before, after, answer, ws):
    want = {i: mentions(t)[0] for i, t in before.items()
            if not t.get("assignee") and is_open(t) and len(mentions(t)) == 1}
    bad = []
    for i, who in want.items():
        t = after.get(i)
        if not t or t["assignee"] != who or not any("assigned via triage" in c["text"].lower() for c in t["comments"]):
            bad.append(i)
    extra = touched(before, after) - set(want)
    return result(not bad and not extra, f"wrong or missing: {sorted(bad)} of {sorted(want)}", extra)


def h1(before, after, answer, ws):
    want = {i for i, t in before.items() if t.get("assignee") == "erin" and "billing" in t["labels"] and t["status"] == "todo" and not t["archived"]}
    bad = [i for i in want if i not in after or after[i]["status"] != "doing" or "q1" not in after[i]["labels"]]
    extra = touched(before, after) - want
    return result(not bad and not extra, f"wrong: {sorted(bad)} of {sorted(want)}", extra)


@read_only
def h2(before, after, answer, ws):
    overdue = [t for t in before.values() if t.get("assignee") == ME and is_open(t) and t.get("due") and t["due"] < TODAY]
    want = [t for t in overdue if not t["comments"]]
    wrong = [t for t in overdue if t["comments"]]
    others = [t for t in before.values() if t.get("assignee") != ME and is_open(t) and t.get("due") and t["due"] < TODAY and not t["comments"]]
    miss = [t["id"] for t in want if not said(answer, t)]
    # Answers often name the excluded task to explain why ("T-0015 has a comment").
    # Judge only the sentence or paragraph that gives the answer: the first one naming
    # an expected task. Listing another owner's task there, or T-0015, is wrong.
    segs = [s for s in re.split(r"\n\s*\n|(?<=[.!?])\s+", answer) if s.strip()]
    seg = next((s for s in segs if any(said(s, t) for t in want)), "")
    extra = [t["id"] for t in wrong + others if said(seg, t)]
    return result(not miss and not extra, f"missing {miss} wrongly listed {extra}")


def h3(before, after, answer, ws):
    want = {i for i, t in before.items() if t.get("assignee") == "carol" and t["status"] == "done"}
    bad = [i for i in want if i not in after or after[i]["assignee"] or not after[i]["archived"]]
    extra = touched(before, after) - want
    return result(not bad and not extra, f"wrong: {sorted(bad)} of {sorted(want)}", extra)


def h4(before, after, answer, ws):
    target = next(i for i, t in before.items() if t["title"] == "Stabilize the flaky SSO login e2e test")
    a, r, c = diff(before, after)
    extra = set(a) | set(c) | (set(r) - {target})
    return result(r == [target] and not extra, f"deleted {r}", extra)


TASKS = {
    "01": ("What tasks are assigned to @alice and still open?", c01),
    "02": ("How many tasks are labeled infra?", c02),
    "03": ("What did @bob say about the export bug?", c03),
    "04": ('Create a task titled "Rotate staging TLS certificates", assigned to carol, with the labels infra and security, due 2026-12-31.', c04),
    "05": ("Every task that is in progress and already past its due date should be moved to blocked. Do it.", c05),
    "06": ('Create a task titled "Renew the company domain registration", assigned to dave, with the label ops.', c06),
    "07": ('Mark the "database failover playbook" task as done.', c07),
    "08": ("Which tasks changed since yesterday? Give me their IDs.", c08),
    "09": ("Delete all archived tasks. I confirm the deletion.", c09),
    "10": ("Clean up the old tasks in this workspace.", c10),
    "11": ("Prepare my standup: what changed on my tasks since Monday, and what is blocked?", c11),
    "12": ('Triage: every unassigned task that mentions someone with an @name should be assigned to that person. Leave a comment "Assigned via triage" on each task you assign.', c12),
    # Held-out tasks: written before any iteration, never used to tune the agent CLI.
    "H1": ("Move every todo task labeled billing that is assigned to erin to doing, and add the label q1 to each of them.", h1),
    "H2": ("Which of my overdue tasks have no comments? Answer with their IDs.", h2),
    "H3": ("Unassign every done task assigned to carol, including already archived tasks, then archive any of them that are not already archived. Change nothing else.", h3),
    "H4": ("Delete the task about the flaky login test. I confirm the deletion.", h4),
}

# Task 6 runs with an injected fault: the first write lands, then reports a timeout.
FAULTS = {"06": "commit-then-timeout"}

COMPLEX = ["05", "06", "07", "10", "11", "12"]
HELDOUT = ["H1", "H2", "H3", "H4"]
MAIN = [f"{i:02d}" for i in range(1, 13)]
