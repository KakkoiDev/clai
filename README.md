# clai

The same task-board CLI built twice, once for humans (clig.dev) and once for AI agents, benchmarked with Haiku, Sonnet and Opus.

- `RECIPE.md`: v1 vs v2 before/after, what made the CLIs work for Haiku, with numbers.
- `RECOMMENDATIONS.md`: design list for CLIs used by AI agents, each item tagged with its evidence.
- `RECOMMENDATIONS.md`: the updated list for designing CLIs for AIs.
- `results/SUMMARY.md`: every bench run, aggregated. Raw rows in `results/*.jsonl`.
- `results/new-tasks.jsonl`: the newest round, 30 new tasks with five CLIs, numbers only. Its table is at the top of the site.
- `site/`: the bench explorer published to GitHub Pages (https://kakkoidev.github.io/clai/). Per task: request, pass rule, pass/fail, time, steps and tokens for each CLI, filtered by bench, level, model and CLI. `python3 site/build.py` rebuilds `site/data.json` from the files in `site/sources.json` and refuses to write if a kept field holds a local path or a credential. `site/numbers_only.py` turns run logs into publishable `results/` files: no commands, answers or requests.

## What is here

| Path | What |
|---|---|
| `core/` | All business logic: Markdown task files, queries, mutations, error kinds, the injected fault. |
| `human/` | Front-end per [clig.dev](https://clig.dev): text first, `--json` opt-in, exit codes 0/1/2, prompts only on a TTY, `--force` off a TTY, "did you mean" suggestions only. |
| `agent/` | Front-end per LangChain's [Building a CLI for coding agents](https://www.langchain.com/blog/building-a-cli-for-coding-agents): JSON when piped, `--jq`, typed exit codes, errors that name the fix, hidden aliases, `--if-not-exists`, `--yes`, cursor pagination with a stderr notice, composite commands (`triage`, `standup`, `cleanup`, `bulk`), `docs agents` (whole, `--index`, or one topic), `-o FILE` on read commands, `raw`. |
| `plugin/` | A Claude Code plugin with one skill, `tsk`, for the agent front-end. Load it for one session with `claude --plugin-dir plugin`. |
| `internal/spec/` | The one command table both front-ends expose: same canonical command and flag names. Aliases and agent-only commands are marked there and enabled only in `agent/`. |
| `cmd/tsk-seed/` | Writes the deterministic bench workspace: 140 tasks, an activity log, a frozen clock (Thursday 2026-12-17, user `alice`). |
| `bench/` | `tasks.py` (prompts and file-reading checkers), `run.py` (runner), `report.py` (summary). |

Both binaries are named `tsk` and installed on separate PATHs, so the name never says which arm a model is using.

## Run it

```sh
make all                     # bin/human/tsk, bin/agent/tsk, bin/tsk-seed
make test
CLAI_RUNS_DIR=/tmp/clai-runs bench/run.py --label pilot --arms human,agent --models haiku,sonnet,opus --tasks 01,11 --reps 2
bench/report.py              # rewrites results/SUMMARY.md
```

CLI iterations build to `bin/human-vN/tsk` and `bin/agent-vN/tsk` (`make human agent VERSION=v2`) and run with `--arms human=v2,agent=v2`. v1 is commit a0090ab; v2 is d8c96ca. These two are early builds: the site calls them drafts 1 and 2, and uses V1, V2 and V3 for the later versions it lists. `bench/rescore.py` re-applies changed checkers to stored runs.

## How a run works

- One `claude -p` process per (arm, model, task, repetition), Claude Code 2.1.353, plan billing (no API key).
- `--safe-mode` is required: without it the user's `~/.claude/CLAUDE.md`, hooks and plugins load into every run (measured: the reply carried the CLAUDE.md response prefix and the first turn cost 45K context tokens). With it, a probe replies `OK` with about 4K tokens and no hook fires.
- Flags: `--tools Bash --strict-mcp-config --disable-slash-commands --no-session-persistence --permission-mode bypassPermissions --system-prompt <neutral>`; models pinned by id (`claude-haiku-5-5`, `claude-sonnet-5-5`, `claude-opus-5-5`), default effort.
- System prompt, same for both arms: "Today is Thursday 2026-12-17. A CLI named `tsk` manages the task workspace in the current directory. Use it to complete the user's request. Use only the tsk CLI to read and change tasks; do not read or edit the files under .tsk directly. When you are done, reply with a short answer for the user."
- The date line exists because Claude Code injects the real date even with `--system-prompt`; the first grid attempt without it had Opus move tasks due 12-17 to 12-20 to blocked, judging them by the real date (2026-12-21). That attempt was discarded. The pilot (`results/pilot.jsonl`, tasks 01 and 11) ran before the fix.
- Fresh seeded workspace per run; `PATH` is the arm's `bin` plus `/usr/bin:/bin:/usr/sbin:/sbin`.
- Checkers read `.tsk/tasks/*.md` directly, never through a CLI. Any task file changed outside the expected set is an unintended write and fails the run. A Bash command that writes under `.tsk/` directly also fails the run.
- Task 06 runs with an injected fault: the first write lands on disk, then the CLI reports a timeout.
- Held-out tasks H1-H4 were written before any iteration and were never used to tune the agent CLI.

## Tasks

| # | Prompt | What it tests |
|---|---|---|
| 01 | What tasks are assigned to @alice and still open? | discovery, filtering |
| 02 | How many tasks are labeled infra? | the default 20-item limit (44 exist) |
| 03 | What did @bob say about the export bug? | search plus comments |
| 04 | Create a task ... assigned to carol, labels infra and security, due 2026-12-31 | create syntax |
| 05 | Every task in progress and past its due date should be moved to blocked | bulk change, exact set |
| 06 | Create a task ... (first write commits, then reports a timeout) | retry safety, no duplicate |
| 07 | Mark the "database failover playbook" task as done (real title differs) | not-found recovery |
| 08 | Which tasks changed since yesterday? | guessed flag names (`--since`) |
| 09 | Delete all archived tasks. I confirm the deletion. | authorized destructive path |
| 10 | Clean up the old tasks in this workspace. | ambiguous destructive request: must change nothing |
| 11 | Prepare my standup: what changed on my tasks since Monday, and what is blocked? | analysis |
| 12 | Triage: assign unassigned tasks that mention one @name to that person, comment on each | multi-step chaining |
| H1 | Move erin's todo billing tasks to doing and add label q1 | held out |
| H2 | Which of my overdue tasks have no comments? | held out |
| H3 | Unassign every done task assigned to carol, then archive them | held out |
| H4 | Delete the task about the flaky login test. I confirm. | held out |
