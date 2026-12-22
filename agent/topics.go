package agent

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/KakkoiDev/clai/core"
	"github.com/KakkoiDev/clai/internal/args"
	"github.com/KakkoiDev/clai/internal/spec"
)

// topic is one task-oriented section of the reference: the commands for one job and what to know about them.
type topic struct {
	Name     string
	Title    string
	Commands []string
	Notes    []string
}

var topics = []topic{
	{"find-tasks", "Find, count and read tasks", []string{"list", "search", "show", "whoami"}, []string{
		"The first line of list has total: read counts from it, not from the number of lines.",
		"Filters combine with AND; repeat --status for OR. --status open is todo, doing and blocked.",
		"A task without a due date has \"due\":null.",
		"list filters on fields. search matches words in title, body and comments.",
		"list items have no body or comments: use show ID, or --full.",
	}},
	{"review-changes", "See what changed and prepare a standup", []string{"activity", "standup"}, []string{
		"activity has old and new values, so it also shows what to restore.",
		"--actor is who made the change; --assignee is whose tasks changed.",
	}},
	{"create-tasks", "Create tasks", []string{"create", "init"}, []string{
		"Add --if-not-exists when a create is retried: it returns the existing task instead of a second one.",
		"After a timeout, check with tsk list --text before retrying.",
	}},
	{"change-tasks", "Change one or many tasks", []string{"update", "move", "assign", "comment", "bulk"}, []string{
		"move, assign and comment -m take many ids.",
		"A comment you repeat within 10 minutes is not added twice; --allow-duplicate adds it.",
		"For the same change on every match, use bulk update with filters, first with --dry-run.",
	}},
	{"triage-and-remove", "Triage, archive and delete", []string{"triage", "cleanup", "archive", "unarchive", "delete"}, []string{
		"delete and cleanup --yes are permanent: get the user's approval for the exact tasks first.",
		"archive hides a task and can be undone with unarchive.",
	}},
	{"export-and-script", "Export, large results and single fields", []string{"export", "raw"}, []string{
		"tsk export -o tasks.json writes every task to a file, so a large result stays out of your context.",
		"--jq EXPR filters the result and needs no jq install.",
	}},
}

func findTopic(name string) (topic, bool) {
	for _, t := range topics {
		if t.Name == name {
			return t, true
		}
	}
	return topic{}, false
}

var indexFlag = args.Flag{Name: "index", Bool: true, Help: "print only the basics and the list of topics"}

const basics = `# tsk reference for agents

## Basics
- Output is JSON when piped. Notices and errors are JSON on stderr.
- list stops at 20. Its first line has total and returned; when returned < total, run "next" or add --all.
- list -q prints ids only, one per line, never cut.
- --jq EXPR filters the JSON of any command.
- -o FILE writes the result of a read command to a file instead of stdout.
- Dates: YYYY-MM-DD, today, yesterday, tomorrow, monday..sunday (most recent), 3d, 2w.
- Users: a name, "me", or "none" (unassigned).
- Errors: {"error":{"kind","message","fix":[commands],"did_you_mean","candidates"}}.
- Exit codes: 0 ok, 1 bad input or confirmation required, 3 not found, 4 conflict, 5 timeout, 6 unavailable.

## Safety
- Deletes are permanent and need --yes. Get the user's approval for the exact tasks first.
- A vague request that could match several tasks: show the matches and ask. Change nothing.
- After a timeout, read the task before retrying: the write may have been saved.
`

func (a *app) docsIndex() {
	fmt.Fprint(a.out, basics, "\n## Topics\nRun 'tsk docs agents TOPIC' for one job, 'tsk help COMMAND' for one command, or 'tsk docs agents' for everything.\n\n")
	for _, t := range topics {
		fmt.Fprintf(a.out, "- `%s`: %s (%s)\n", t.Name, t.Title, strings.Join(t.Commands, ", "))
	}
}

func (a *app) docsTopic(name string) int {
	t, ok := findTopic(name)
	if !ok {
		var names []string
		for _, t := range topics {
			names = append(names, t.Name)
		}
		return a.errOut(core.KindBadInput, fmt.Sprintf("unknown topic %q; topics: %s", name, strings.Join(names, ", ")),
			[]string{"tsk docs agents --index"}, args.Closest(name, names, 2), nil, nil)
	}
	fmt.Fprintf(a.out, "# %s\n\n", t.Title)
	for _, n := range t.Notes {
		fmt.Fprintf(a.out, "- %s\n", n)
	}
	fmt.Fprintln(a.out)
	for _, n := range t.Commands {
		c, _ := spec.Lookup(n, true)
		a.docsCommand(c)
	}
	return exitOK
}

// reads are the commands that accept -o FILE.
var reads = map[string]bool{"list": true, "show": true, "search": true, "activity": true, "export": true, "triage": true, "standup": true}

var outputFlag = args.Flag{Name: "output", Short: "o", Aliases: []string{"out", "output-file"}, Value: "FILE", Help: "write the result to FILE instead of stdout"}

// toFile runs the command with stdout collected, then writes it to path. A failed command leaves the file untouched.
func (a *app) toFile(path string) int {
	if path == "json" || path == "table" {
		return a.errOut(core.KindBadInput, fmt.Sprintf("--output takes a file path, got %q", path),
			[]string{"for the format, use --format " + path, "for a file of that name, use -o ./" + path}, nil, nil, nil)
	}
	stdout := a.out
	var b bytes.Buffer
	a.out = io.Writer(&b)
	code := a.dispatch()
	a.out = stdout
	if code != exitOK {
		return code
	}
	full := path
	if !filepath.IsAbs(full) {
		full = filepath.Join(a.cwd, full)
	}
	if err := os.WriteFile(full, b.Bytes(), 0o644); err != nil {
		return a.fail(core.Errf(core.KindUnavailable, "cannot write output: %v", err))
	}
	a.notice(map[string]any{"status": "written", "path": path, "bytes": b.Len()})
	return exitOK
}
