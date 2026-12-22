---
name: tsk
description: Use when a request is about tasks on a tsk board, including finding or counting tasks, who owns what, due or overdue work, recent changes, standups, triage, creating or changing tasks, comments, and archiving or deleting. Covers which tsk command does each job and how to change tasks safely.
---

# Work with a tsk board

`tsk` prints JSON when piped; notices and errors are JSON on stderr. "me" is the
current user in every filter. Check who that is with `tsk whoami`.

## Pick the command

| Job | Start with | More |
|---|---|---|
| Find, count or read tasks | `tsk list --assignee me --status doing`, `tsk search WORDS`, `tsk show ID` | `tsk docs agents find-tasks` |
| See what changed, prepare a standup | `tsk activity --modified-after monday`, `tsk standup` | `tsk docs agents review-changes` |
| Create a task | `tsk create TITLE --assignee USER --label LABEL --due DATE` | `tsk docs agents create-tasks` |
| Change one or many tasks | `tsk move STATUS ID ID`, `tsk assign USER ID ID`, `tsk comment ID ID -m TEXT` | `tsk docs agents change-tasks` |
| Triage, archive or delete | `tsk triage`, `tsk cleanup` | `tsk docs agents triage-and-remove` |
| Export, large results, one field | `tsk export -o FILE`, `tsk raw get ID FIELD` | `tsk docs agents export-and-script` |

Read a topic only when the start command is not enough. `tsk help COMMAND` has
every flag of one command.

## Read results correctly

- `tsk list` stops at 20 tasks. The first line has `total` and `returned`. Take
  counts from `total`; add `--all` to get every task.
- List items have no body or comments. Use `tsk show ID`, or `--full` on a list.
- `--status open` is todo, doing and blocked. A task without a due date has
  `"due":null`.
- For ids to pass to another command, use `tsk list --overdue -q`. It is never cut.
- Filter with `--jq EXPR` instead of reading a large result. To keep one for
  later steps, write it to a file with `-o FILE`.

## Change tasks safely

1. List the tasks the request covers and check the set against the request.
2. For the same change on every match, preview it:
   `tsk bulk update --overdue --set-status blocked --dry-run`.
3. Make the change, then read the result and compare it with the request.

- When a request could match several tasks, or does not say what to change,
  show the matches and ask. Change nothing.
- Deletes are permanent. Pass `--yes` only when the user approved deleting those
  exact tasks. Archiving can be undone with `tsk unarchive ID`.
- After a timeout, read the task before retrying: the write may have been saved.
  Retry a create with `--if-not-exists`.
- A comment you repeat within 10 minutes is not added twice, so a retry is safe.
- Errors carry `fix` commands. Run the one that fits the request.
