// Package spec is the single command surface both front-ends expose: the
// same canonical command and flag names. Hidden aliases and agent-only
// commands are marked here and enabled only by the agent front-end.
package spec

import (
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/KakkoiDev/clai/core"
	"github.com/KakkoiDev/clai/internal/args"
)

type Command struct {
	Name      string
	Aliases   []string // hidden, agent front-end only
	Args      string
	Summary   string
	Flags     []args.Flag
	Examples  []string
	AgentOnly bool
}

var (
	fStatus   = args.Flag{Name: "status", Multi: true, Aliases: []string{"state", "statuses"}, Value: "STATUS", Help: "todo, doing, blocked, done, or open for all but done (repeatable)"}
	fAssignee = args.Flag{Name: "assignee", Aliases: []string{"owner", "user", "assigned-to", "assigned", "who", "person"}, Value: "USER", Help: "a user name, me, or none"}
	fLabel    = args.Flag{Name: "label", Aliases: []string{"tag", "labels", "tags"}, Value: "LABEL", Help: "has this label"}
	fText     = args.Flag{Name: "text", Aliases: []string{"query", "q", "grep", "search", "contains", "match"}, Value: "TEXT", Help: "title, body or comments contain TEXT"}
	fOverdue  = args.Flag{Name: "overdue", Bool: true, Aliases: []string{"late", "past-due"}, Help: "open tasks whose due date has passed"}
	fDueBef   = args.Flag{Name: "due-before", Aliases: []string{"due-by", "before"}, Value: "DATE", Help: "due date before DATE"}
	fModAfter = args.Flag{Name: "modified-after", Aliases: []string{"since", "start-time", "after", "updated-since", "changed-since", "modified-since", "updated-after", "changed-after", "from"}, Value: "DATE", Help: "changed on or after DATE (YYYY-MM-DD, yesterday, monday, 3d)"}
	fMentions = args.Flag{Name: "mentions", Aliases: []string{"mentioning", "mention"}, Value: "USER", Help: "body or comments mention @USER"}
	fArchived = args.Flag{Name: "archived", Bool: true, Help: "only archived tasks"}
	fInclArch = args.Flag{Name: "include-archived", Bool: true, Aliases: []string{"with-archived"}, Help: "include archived tasks"}
	fAll      = args.Flag{Name: "all", Short: "a", Bool: true, Help: "no limit"}
	fLimit    = args.Flag{Name: "limit", Short: "n", Aliases: []string{"max", "page-size", "count-limit"}, Value: "N", Help: "show at most N tasks (default 20)"}
	fQuiet    = args.Flag{Name: "quiet", Short: "q", Bool: true, Aliases: []string{"ids-only", "ids"}, Help: "print ids only"}
	fTitle    = args.Flag{Name: "title", Aliases: []string{"name", "summary", "subject"}, Value: "TEXT", Help: "task title"}
	fCStatus  = args.Flag{Name: "status", Aliases: []string{"state"}, Value: "STATUS", Help: "todo, doing, blocked or done"}
	fCLabel   = args.Flag{Name: "label", Multi: true, Aliases: []string{"tag", "labels", "tags"}, Value: "LABEL", Help: "add a label (repeatable, or comma-separated)"}
	fDue      = args.Flag{Name: "due", Aliases: []string{"due-date", "deadline", "due-on"}, Value: "DATE", Help: "due date (YYYY-MM-DD, tomorrow, friday), or none"}
	fBody     = args.Flag{Name: "body", Aliases: []string{"description", "desc", "details", "notes"}, Value: "TEXT", Help: "description"}
	fAddLabel = args.Flag{Name: "add-label", Multi: true, Aliases: []string{"add-tag", "label", "tag"}, Value: "LABEL", Help: "add a label (repeatable)"}
	fRmLabel  = args.Flag{Name: "remove-label", Multi: true, Aliases: []string{"remove-tag", "rm-label", "delete-label", "untag"}, Value: "LABEL", Help: "remove a label (repeatable)"}
	fMessage  = args.Flag{Name: "message", Short: "m", Aliases: []string{"text", "body", "comment"}, Value: "TEXT", Help: "comment text"}
	fAllowDup = args.Flag{Name: "allow-duplicate", Bool: true, Aliases: []string{"again", "allow-duplicates"}, Help: "add the comment even if you posted the same text in the last 10 minutes"}
	fID       = args.Flag{Name: "id", Value: "ID", Help: "only this task"}
	fActor    = args.Flag{Name: "actor", Aliases: []string{"by", "changed-by", "author"}, Value: "USER", Help: "only changes made by USER (me for yours)"}
)

func filterFlags() []args.Flag {
	return []args.Flag{fStatus, fAssignee, fLabel, fText, fOverdue, fDueBef, fModAfter, fMentions, fArchived, fInclArch}
}

var Commands = []Command{
	{Name: "list", Aliases: []string{"ls", "find", "query", "tasks", "filter"}, Summary: "List tasks, filtered",
		Flags:    append(filterFlags(), fAll, fLimit, fQuiet),
		Examples: []string{"tsk list --assignee me --status doing", "tsk list --label infra --all", "tsk list --overdue -q"}},
	{Name: "show", Aliases: []string{"get", "view", "cat", "info", "read", "describe"}, Args: "ID", Summary: "Show one task with its comments",
		Examples: []string{"tsk show T-0012"}},
	{Name: "search", Aliases: []string{"grep", "lookup"}, Args: "WORDS...", Summary: "Find tasks by words in title, body or comments",
		Flags: []args.Flag{fInclArch, fAll}, Examples: []string{"tsk search csv export"}},
	{Name: "create", Aliases: []string{"new", "add", "make"}, Args: "[TITLE]", Summary: "Create a task",
		Flags:    []args.Flag{fTitle, fCStatus, fAssignee, fCLabel, fDue, fBody},
		Examples: []string{`tsk create "Fix login redirect" --assignee bob --label auth --due friday`}},
	{Name: "update", Aliases: []string{"edit", "set", "modify", "change"}, Args: "ID", Summary: "Change fields of a task",
		Flags:    []args.Flag{fTitle, fCStatus, fAssignee, fDue, fBody, fAddLabel, fRmLabel},
		Examples: []string{"tsk update T-0012 --due 2026-12-31 --add-label urgent", "tsk list --overdue -q | xargs -I{} tsk update {} --due friday"}},
	{Name: "move", Aliases: []string{"transition", "mark"}, Args: "STATUS ID...", Summary: "Set the status of one or more tasks",
		Examples: []string{"tsk move done T-0012", "tsk list --overdue -q | xargs tsk move blocked"}},
	{Name: "assign", Aliases: []string{"reassign"}, Args: "USER ID...", Summary: "Assign tasks to a user (none to unassign)",
		Examples: []string{"tsk assign bob T-0012 T-0013", "tsk assign none T-0012"}},
	{Name: "comment", Aliases: []string{"note", "reply"}, Args: "ID [TEXT]", Summary: "Add a comment to a task",
		Flags: []args.Flag{fMessage, fAllowDup}, Examples: []string{`tsk comment T-0012 "Fixed in the next release"`}},
	{Name: "archive", Args: "ID...", Summary: "Archive tasks (hidden from list, kept on disk)",
		Examples: []string{"tsk archive T-0012"}},
	{Name: "unarchive", Aliases: []string{"restore"}, Args: "ID...", Summary: "Restore archived tasks",
		Examples: []string{"tsk unarchive T-0012"}},
	{Name: "delete", Aliases: []string{"rm", "remove", "del", "destroy"}, Args: "ID...", Summary: "Delete tasks permanently",
		Examples: []string{"tsk delete T-0012"}},
	{Name: "activity", Aliases: []string{"log", "history", "changes", "events"}, Summary: "Show the change log",
		Flags:    []args.Flag{fModAfter, fActor, fAssignee, fID, fAll, fLimit},
		Examples: []string{"tsk activity --modified-after monday", "tsk activity --id T-0012", "tsk activity --actor dave --modified-after today"}},
	{Name: "export", Aliases: []string{"dump"}, Summary: "Print every task as JSON",
		Flags: []args.Flag{fInclArch}, Examples: []string{"tsk export > backup.json"}},
	{Name: "whoami", Aliases: []string{"me"}, Summary: "Print the current user and date"},
	{Name: "init", Summary: "Create a workspace in the current directory"},
	{Name: "help", Args: "[COMMAND]", Summary: "Show help"},

	// Agent-only commands (LangChain "do common jobs in one call", docs, escape hatch).
	{Name: "triage", Aliases: []string{"inbox", "todo"}, Summary: "My open tasks, overdue tasks, and unassigned tasks that mention someone, with fix commands", AgentOnly: true,
		Flags: []args.Flag{fAssignee}, Examples: []string{"tsk triage"}},
	{Name: "standup", Aliases: []string{"report", "summary", "status-report"}, Summary: "What changed on a user's tasks since DATE, and what is blocked", AgentOnly: true,
		Flags: []args.Flag{fModAfter, fAssignee}, Examples: []string{"tsk standup --since monday"}},
	{Name: "cleanup", Aliases: []string{"prune", "purge"}, Summary: "Find archived and old done tasks; delete them with --yes", AgentOnly: true,
		Flags:    []args.Flag{{Name: "dry-run", Bool: true, Help: "list only (default)"}, {Name: "yes", Short: "y", Bool: true, Help: "delete the candidates"}, {Name: "older-than", Value: "DATE", Help: "done tasks not changed since DATE (default 30d)"}},
		Examples: []string{"tsk cleanup", "tsk cleanup --yes"}},
	{Name: "bulk", Aliases: []string{"batch", "update-many"}, Args: "update", Summary: "Update every task matching filters: --set-status, --set-assignee, --add-label", AgentOnly: true,
		Flags: append(filterFlags(),
			args.Flag{Name: "set-status", Aliases: []string{"to-status", "new-status"}, Value: "STATUS", Help: "new status"},
			args.Flag{Name: "set-assignee", Aliases: []string{"to-assignee", "new-assignee"}, Value: "USER", Help: "new assignee"},
			args.Flag{Name: "add-label", Multi: true, Value: "LABEL", Help: "add a label"},
			args.Flag{Name: "remove-label", Multi: true, Value: "LABEL", Help: "remove a label"},
			args.Flag{Name: "dry-run", Bool: true, Help: "show what would change"}),
		Examples: []string{"tsk bulk update --status doing --overdue --set-status blocked --dry-run"}},
	{Name: "guide", Aliases: []string{"cheatsheet", "howto", "quickstart"}, Summary: "Common jobs, one command each (start here)", AgentOnly: true},
	{Name: "docs", Args: "agents [TOPIC]", Summary: "Print the command reference for agents, whole or one topic", AgentOnly: true},
	{Name: "raw", Args: "get|set ID FIELD [VALUE]", Summary: "Read or write one field directly (escape hatch)", AgentOnly: true},
}

// Lookup finds a command by canonical name, or by alias when aliases is true.
func Lookup(name string, agent bool) (*Command, bool) {
	for i := range Commands {
		c := &Commands[i]
		if c.AgentOnly && !agent {
			continue
		}
		if c.Name == name {
			return c, true
		}
		if agent {
			for _, a := range c.Aliases {
				if a == name {
					return c, true
				}
			}
		}
	}
	return nil, false
}

func Names(agent bool) []string {
	var out []string
	for _, c := range Commands {
		if !c.AgentOnly || agent {
			out = append(out, c.Name)
		}
	}
	return out
}

// ValidateArgs rejects positional arguments a command would otherwise ignore.
// Commands that accept free text keep their existing word-joining behavior.
func ValidateArgs(c *Command, p *args.Parsed) error {
	invalid := false
	switch c.Name {
	case "list", "activity", "export", "whoami", "init", "triage", "standup", "cleanup":
		invalid = len(p.Pos) != 0
	case "help":
		invalid = len(p.Pos) > 1
	case "docs":
		invalid = len(p.Pos) == 0 || len(p.Pos) > 2 || p.Pos[0] != "agents"
	case "bulk":
		invalid = len(p.Pos) > 1
	case "raw":
		invalid = len(p.Pos) > 3 && p.Pos[0] == "get"
	case "create":
		invalid = p.Has("title") && len(p.Pos) > 0
	}
	if invalid {
		return core.Errf(core.KindBadInput, "unexpected arguments for 'tsk %s'; run 'tsk help %s' for usage", c.Name, c.Name)
	}
	return nil
}

// Filter builds a core.Filter from parsed filter flags.
func Filter(p *args.Parsed, now time.Time) (core.Filter, error) {
	f := core.Filter{
		Assignee: p.Str("assignee"), Label: p.Str("label"), Text: p.Str("text"),
		Overdue: p.Bools["overdue"], DueBefore: p.Str("due-before"), Mentions: p.Str("mentions"),
	}
	for _, s := range p.List("status") {
		f.Status = append(f.Status, strings.Split(s, ",")...)
	}
	if v := p.Str("modified-after"); v != "" {
		t, err := core.ParseDate(v, now)
		if err != nil {
			return f, err
		}
		f.ModifiedAfter = &t
	}
	if p.Bools["archived"] {
		f.Archived = "only"
	} else if p.Bools["include-archived"] {
		f.Archived = "include"
	}
	return f, nil
}

// Limit returns the list limit: 0 means none.
func Limit(p *args.Parsed) (int, error) {
	if p.Bools["all"] || p.Bools["quiet"] && !p.Has("limit") {
		return 0, nil
	}
	if v := p.Str("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return 0, core.Errf(core.KindBadInput, "invalid --limit %q: use a whole number", v)
		}
		return n, nil
	}
	return 20, nil
}

// SplitIDs expands an argument that holds several whitespace-separated ids
// ("T-1 T-2", or "$(tsk list -q)" in a shell that does not split words).
// An argument with any non-id word is kept whole: it may be a title.
func SplitIDs(pos []string) []string {
	var out []string
	for _, a := range pos {
		f := strings.Fields(a)
		ok := len(f) > 1
		for _, w := range f {
			if _, isID := core.NormalizeID(w); !isID {
				ok = false
			}
		}
		if ok {
			out = append(out, f...)
		} else {
			out = append(out, a)
		}
	}
	return out
}

// ValueAndIDs splits "VALUE ID..." (move STATUS IDS, assign USER IDS). It also
// accepts the value last ("ID... VALUE") when the first argument is an id and
// the last is not.
func ValueAndIDs(pos []string) (string, []string) {
	pos = SplitIDs(pos)
	if len(pos) == 0 {
		return "", nil
	}
	if _, firstID := core.NormalizeID(pos[0]); firstID && len(pos) > 1 {
		if _, lastID := core.NormalizeID(pos[len(pos)-1]); !lastID {
			return pos[len(pos)-1], pos[:len(pos)-1]
		}
	}
	return pos[0], pos[1:]
}

var statusVerbs = map[string]string{"done": "done", "complete": "done", "close": "done", "finish": "done",
	"start": "doing", "begin": "doing", "block": "blocked", "reopen": "todo"}

// Rewrite maps commands agents guess (done ID, label add ID L, comments ID,
// comment list ID) to the canonical command line. ok is false when argv is
// not one of them.
func Rewrite(argv []string) ([]string, bool) {
	if len(argv) < 2 {
		return nil, false
	}
	rest := argv[1:]
	switch argv[0] {
	case "label", "labels", "tag":
		flag := "--add-label"
		switch rest[0] {
		case "add":
			rest = rest[1:]
		case "remove", "rm", "delete":
			flag, rest = "--remove-label", rest[1:]
		}
		if len(rest) < 2 {
			return nil, false
		}
		out := []string{"update", rest[0]}
		for _, l := range rest[1:] {
			out = append(out, flag, l)
		}
		return out, true
	case "comments":
		return append([]string{"show"}, rest...), true
	case "comment":
		if (rest[0] == "list" || rest[0] == "ls" || rest[0] == "show") && len(rest) > 1 {
			return append([]string{"show"}, rest[1:]...), true
		}
		return nil, false
	}
	if st, ok := statusVerbs[argv[0]]; ok {
		return append([]string{"move", st}, rest...), true
	}
	return nil, false
}

// JSONFields describes the JSON objects a command prints, from the core struct tags; "" when it prints none.
func JSONFields(cmd string) string {
	switch cmd {
	case "list", "show", "search", "export", "create", "update":
		return tags(core.Task{}) + "; comments[]: " + tags(core.Comment{})
	case "activity":
		return tags(core.Event{})
	}
	return ""
}

func tags(v any) string {
	t := reflect.TypeOf(v)
	var out []string
	for i := 0; i < t.NumField(); i++ {
		if n := strings.Split(t.Field(i).Tag.Get("json"), ",")[0]; n != "" && n != "-" {
			out = append(out, n)
		}
	}
	return strings.Join(out, ", ")
}
