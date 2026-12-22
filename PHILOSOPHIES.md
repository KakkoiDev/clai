# Philosophies

The benchmark builds the human front-end and the AI front-end over the same core. The final AI binary uses `FEATURES=me,onearg,manyc`, as did the preceding smoke and rerun. Optional features excluded from that build are not claimed here. Rows marked v6 describe the next build, `FEATURES=me,onearg,manyc,topics,outfile`, measured in the "Final, AI CLI with help by topic and a skill" bench on the [results page](https://kakkoidev.github.io/clai/).

| Rule | Human CLI | AI CLI |
|---|---|---|
| Business rules and storage | Shared core, task files and activity log | Same core, task files and activity log |
| Default output | Readable tables and short messages | Tables on a terminal; JSON when piped |
| Explicit machine output | `--json` | `--json` or `--format json` |
| Output streams | Results on stdout; errors and notices on stderr | Results on stdout; structured errors and notices on stderr |
| Errors | Plain explanation with usage or recovery suggestions | JSON error with kind, message and applicable fix commands or candidates |
| Exit status | 0 success, 1 failure, 2 usage error | 0 success; separate codes for input, missing task, conflict, timeout and unavailable store |
| Help | Command help, examples, JSON field names | Command help, examples, JSON field names, embedded agent docs |
| Help by job (v6) | Command help only | `docs agents --index` prints the basics and a topic list; `docs agents TOPIC` prints one job's commands |
| Large results (v6) | Shell redirection | `-o FILE` on read commands, with a notice on stderr; shell redirection also works |
| Agent skill (v6) | None | `plugin/skills/tsk/SKILL.md`: which command does each job, and how to change tasks safely |
| Guessed names | Suggestions for mistakes | Suggestions plus hidden command and flag aliases |
| Missing input | Prompts on a terminal; usage error otherwise | Error with an example command; no interactive prompt |
| Destructive confirmation | Prompt on a terminal; `--force` otherwise | Explicit `--yes` (also accepts force/confirm aliases) |
| Repeated create | Duplicate-title conflict | Conflict, or return existing task with `--if-not-exists` |
| Repeated comment (after the benches) | The same text from the same author within 10 minutes is not added again; `--allow-duplicate` adds it | Same rule and flag, with a structured notice |
| Missing due date (after the benches) | `null` in `--json` | `null` |
| Open tasks (after the benches) | `--status open` means todo, doing and blocked | Same |
| Several ids in one word (after the benches) | Split into ids; `comment` still takes one task | Split into ids. The benched builds refused them (`onearg`, now removed) |
| List data | Task table; full records with `--json` | Lean records; body and comments with `--full` |
| List completeness | Readable truncation notice; `--all` | Total and returned in data; cursor and next command when more remain |
| One record per line | IDs with `-q` | IDs with `-q`; JSON array records each on their own line |
| Ownership scope | Readable count of matching tasks assigned to you (table mode) | `yours` count in the list header when no assignee filter is supplied |
| Current identity and date | `whoami` and workspace configuration | Also included in list output |
| Filtering JSON | Pipe `--json` into external jq; field names in help | Built-in `--jq`; syntax compiled before writes; advisory absent-field checks for simple paths and projections |
| Moving IDs between commands | `list -q` and xargs example in update help | Same shell pipeline example |
| Updating tasks | Exactly one ID per update; use xargs for multiple updates | Exactly one effective ID in this build; filter-based `bulk update` also available |
| Activity narrowing | `activity --actor USER`; readable rows | Same filter; structured narrowing notice for more than 50 unfiltered changes |
| Inspecting an update | Short `tsk show ID` suggestion after a text-mode update | Structured inspection suggestion after an update; it does not assert correctness |
| Mention provenance | Description and comments shown separately by `show` | Triage additionally separates mentions in the description and in comments; description-only mentions require inspection |
| Composite commands | Compose basic commands with the shell | `triage`, `standup`, `cleanup`, `bulk`, `docs`, `raw` |
| Large-board performance | Config-only help, by-ID reads, reload after external changes | Same shared performance fixes |

Implementation: `human/human.go`, `agent/agent.go`, `internal/spec/spec.go`, and `core/`. Scope counts, lint and inspection suggestions are usability changes, not guarantees that an agent's plan matches a request. Triage still considers both description and comment mentions; it now reports their provenance instead of silently treating them as interchangeable.
