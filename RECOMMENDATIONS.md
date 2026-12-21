# Designing CLIs for AI agents: recommendations (2026-12-21)

Sources:

- clig.dev, for the human CLI.
- The LangChain agent-CLI post, for the AI CLI.
- This repo's bench: 960 runs on Haiku, Sonnet and Opus across two CLI versions. Details in `RECIPE.md`.

Each item carries an evidence tag:

- **[measured]**: the v1 to v2 change, or the arm difference, shows it.
- **[observed]**: seen in transcripts, not isolated.
- **[unexercised]**: the bench never triggered it.
- **[guide]**: guide advice the bench did not test.

## 0. Build a good human CLI first [measured]

- A faithful clig CLI already gives you `--json`, the stdout/stderr split, meaningful exit codes, "did you mean", suggested commands and no prompts off a TTY.
- Sonnet and Opus scored 100% on it on every task except the vague destructive one (task 10).
- Most "agent-friendly" advice is clig advice.

## 1. Read your agents' transcripts and fix what they trip on [measured]

- The biggest gains came from one pass over v1 failure logs, not from the guides:
  - failed calls fell 36%;
  - unknown command or flag errors fell 62%;
  - Haiku on the AI CLI went from 91% to 96%.
- Agents use your CLI the way they use every other CLI: through `head`, `grep`, `wc`, `$(...)` and `xargs`. Design for those pipes.

## Data and output

2. **Put completeness in the data, on the first line. [measured, revises LangChain]**
   - Return `total`, `returned` and the command for the rest, in stdout.
   - A stderr notice dies in `2>&1 | head` and `| grep`.
   - Task 02 (count past one page): Haiku 2/5 to 5/5.
3. **One record per line in piped JSON. [measured]**
   - Valid JSON whose items each sit on one line.
   - `head -N` then shows N records and `grep -c` counts records.
   - Median context dropped on 11 of 16 tasks.
4. **Make the ids-only mode plain text and never truncated. [measured]**
   - `-q` is the input to `$(...)` and `xargs`.
   - A JSON array or a silent 20-item cap there turns a delete into a wrong delete or a partial one.
5. **Lean by default, heavy fields opt-in; one shape; `[]`, never null.** [guide; no failure traced to these]

## Input

6. **Accept ids however the shell delivers them. [measured]**
   - One argument holding `"T-1 T-2"` or a newline-joined `$(...)` must work: zsh does not split words.
   - Split only when every word is an id, so titles still work.
7. **Accept either argument order when it is unambiguous. [measured]** `move T-1 doing` as well as `move doing T-1`.
8. **Map the commands and flags agents guess. [measured]**
   - Collect the guesses from transcripts: `done ID`, `label add`, `comments ID`, `--since`.
   - Agent CLI: run the canonical form.
   - Human CLI: print the canonical command and do not run it.
   - Both cut unknown-command errors.

## Safety

9. **For vague destructive requests, ship a command whose default is a dry run. [measured, largest effect]**
   - Task 10, "Clean up the old tasks": 15/15 with `cleanup`, 0/15 without it, in both grids.
   - The safe path must be the shortest path. Error text cannot do this job, because no error ever fires.
10. **Deletes refuse without an explicit flag, and the refusal says "confirm with the user first". [measured]**
    - 100% on both CLIs for the confirmed-delete tasks.
    - `--force` (clig) and `--yes` (LangChain) worked equally. Accept both.
11. **Typed exit codes and "check before retrying" on a timeout that hides a successful write. [observed]**
    - 15/15 on both CLIs in both grids.
    - The plain clig error was enough here. Keep typed codes for scripts and weaker models, but do not expect them to move success alone.
12. **Idempotent create (`--if-not-exists`). [unexercised]** Rarely used; the retry task passed without it.

## Discovery

13. **Bare help leads with examples, the exit-code table, and who "me" is. [measured, partial]**
    - Every model read help about once per run and did not loop.
    - Naming the current user lifted H2 Haiku from 1/5 to 3/5. Two runs still ignored "my".
    - The data itself should mark what is mine.
14. **`docs agents`, a raw escape hatch, cursor pagination. [unexercised]**
    - 2, 0 and 0 uses. Cheap to keep, no evidence they help.
    - Agents reach for `--all`, so support `--all` well.

## Composite commands

15. **One call for each frequent multi-step job, returning the follow-up commands. [measured, mixed]**
    - Worth it where the job is dangerous (`cleanup`) or long.
    - No success gain on reads that one `list` covers; Sonnet and Opus compose small commands correctly.

## Verifying your own CLI

16. **Bench with `claude -p --safe-mode`, a frozen fixture date stated in the prompt, and checkers that read files directly.**
    - Without safe mode, user config leaks into the run (45K vs 4K tokens).
    - Without the date line, models use the real date.
17. **Hand-grade a sample of every checker's failures before trusting a rate.**
    - The H2 checker first failed 28/30 correct answers, which named the excluded task in order to explain it.
18. **Keep before/after grids identical, and say when held-out tasks stopped being held out.** Fixes learned from a task's logs make that task a training task.
