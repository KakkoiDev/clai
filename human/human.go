// Package human is the clig.dev front-end: human-readable output first,
// --json opt-in, exit codes 0/1/2, prompts only on a terminal, --force for
// destructive operations off a terminal, suggestions but no hidden aliases.
package human

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/KakkoiDev/clai/core"
	"github.com/KakkoiDev/clai/internal/args"
	"github.com/KakkoiDev/clai/internal/render"
	"github.com/KakkoiDev/clai/internal/spec"
)

const (
	exitOK    = 0
	exitFail  = 1
	exitUsage = 2
)

type app struct {
	stdin       io.Reader
	out, errw   io.Writer
	inTTY, oTTY bool
	cwd         string
	cmd         *spec.Command
	p           *args.Parsed
	st          *core.Store
}

var globalFlags = []args.Flag{
	{Name: "json", Bool: true, Help: "print JSON instead of text"},
	{Name: "force", Short: "f", Bool: true, Help: "do not ask for confirmation"},
	{Name: "yes", Short: "y", Bool: true, Help: "same as --force"},
	{Name: "help", Short: "h", Bool: true, Help: "show help"},
	{Name: "no-pager", Bool: true, Help: "never pipe output through a pager"},
}

func Main() int {
	cwd, _ := os.Getwd()
	a := &app{stdin: os.Stdin, out: os.Stdout, errw: os.Stderr, inTTY: render.IsTTY(os.Stdin), oTTY: render.IsTTY(os.Stdout), cwd: cwd}
	return a.run(os.Args[1:])
}

func (a *app) run(argv []string) (code int) {
	w := &render.CheckedWriter{Writer: a.out}
	a.out = w
	defer func() {
		a.out = w.Writer
		if w.Err != nil && code == exitOK {
			code = a.fail(core.Errf(core.KindUnavailable, "cannot write output: %v", w.Err))
		}
	}()
	if len(argv) == 0 {
		a.usage(a.out)
		return exitOK
	}
	name := argv[0]
	if name == "--help" || name == "-h" {
		a.usage(a.out)
		return exitOK
	}
	if name == "--version" {
		fmt.Fprintln(a.out, "tsk 1.0.0")
		return exitOK
	}
	if rw, ok := spec.Rewrite(argv); ok {
		shown := argv[0]
		if shown == "comment" {
			shown += " " + argv[1]
		}
		fmt.Fprintf(a.errw, "Error: unknown command %q.\nDid you mean: tsk %s\n", shown, strings.Join(rw, " "))
		return exitUsage
	}
	cmd, ok := spec.Lookup(name, false)
	if !ok {
		fmt.Fprintf(a.errw, "Error: unknown command %q.\n", name)
		if s := args.Closest(name, spec.Names(false), 1); len(s) > 0 {
			fmt.Fprintf(a.errw, "Did you mean %q?\n", s[0])
		}
		fmt.Fprintln(a.errw, "Run 'tsk help' to see all commands.")
		return exitUsage
	}
	a.cmd = cmd
	p, err := args.Parse(argv[1:], append(append([]args.Flag{}, cmd.Flags...), globalFlags...), false)
	if err != nil {
		switch e := err.(type) {
		case *args.UnknownFlagError:
			fmt.Fprintf(a.errw, "Error: unknown flag %s for 'tsk %s'.\n", e.Flag, cmd.Name)
			if len(e.Suggest) > 0 {
				fmt.Fprintf(a.errw, "Did you mean --%s?\n", e.Suggest[0])
			}
		default:
			fmt.Fprintf(a.errw, "Error: %v.\n", err)
		}
		fmt.Fprintf(a.errw, "Run 'tsk help %s' to see its flags.\n", cmd.Name)
		return exitUsage
	}
	a.p = p
	if p.Bools["help"] || cmd.Name == "help" {
		if cmd.Name == "help" {
			if err := spec.ValidateArgs(cmd, p); err != nil {
				return a.fail(err)
			}
		}
		if cmd.Name == "help" && len(p.Pos) > 0 {
			c, ok := spec.Lookup(p.Pos[0], false)
			if !ok {
				fmt.Fprintf(a.errw, "Error: unknown command %q. Run 'tsk help' to see all commands.\n", p.Pos[0])
				return exitUsage
			}
			a.cmdHelp(c)
			return exitOK
		}
		if cmd.Name == "help" {
			a.usage(a.out)
		} else {
			a.cmdHelp(cmd)
		}
		return exitOK
	}
	if err := spec.ValidateArgs(cmd, p); err != nil {
		return a.fail(err)
	}
	if cmd.Name == "init" {
		u := os.Getenv("USER")
		if _, err := core.Init(a.cwd, u); err != nil {
			return a.fail(err)
		}
		if p.Bools["json"] {
			return a.json(map[string]string{"workspace": a.cwd + "/" + core.DirName})
		}
		fmt.Fprintf(a.out, "Created an empty workspace in %s/%s\n", a.cwd, core.DirName)
		return exitOK
	}
	st, err := core.Open(a.cwd)
	if err != nil {
		return a.fail(err)
	}
	a.st = st
	switch cmd.Name {
	case "list":
		return a.list()
	case "show":
		return a.show()
	case "search":
		return a.search()
	case "create":
		return a.create()
	case "update":
		return a.update()
	case "move":
		return a.multi("STATUS", func(id, v string) (core.Task, error) { return st.Update(id, core.Patch{Status: &v}) }, "moved to %s")
	case "assign":
		return a.multi("USER", func(id, v string) (core.Task, error) { return st.Update(id, core.Patch{Assignee: &v}) }, "assigned to %s")
	case "comment":
		return a.comment()
	case "archive":
		yes := true
		return a.multi("", func(id, _ string) (core.Task, error) { return st.Update(id, core.Patch{Archived: &yes}) }, "archived")
	case "unarchive":
		no := false
		return a.multi("", func(id, _ string) (core.Task, error) { return st.Update(id, core.Patch{Archived: &no}) }, "restored")
	case "delete":
		return a.delete()
	case "activity":
		return a.activity()
	case "export":
		ts, err := st.Query(core.Filter{Archived: map[bool]string{true: "include", false: "exclude"}[p.Bools["include-archived"]]})
		if err != nil {
			return a.fail(err)
		}
		return a.json(ts)
	case "whoami":
		if p.Bools["json"] {
			return a.json(map[string]string{"user": st.User(), "today": st.Now().Format("2006-01-02")})
		}
		fmt.Fprintf(a.out, "%s (today is %s)\n", st.User(), st.Now().Format("Monday 2006-01-02"))
		return exitOK
	}
	return exitOK
}

func (a *app) json(v any) int {
	enc := json.NewEncoder(a.out)
	enc.SetIndent("", "  ")
	enc.Encode(v)
	return exitOK
}

// fail renders a core error for a person: what happened, then what to do.
func (a *app) fail(err error) int {
	e := core.AsError(err)
	fmt.Fprintf(a.errw, "Error: %s.\n", strings.TrimSuffix(e.Msg, "."))
	if len(e.Candidates) > 0 {
		fmt.Fprintln(a.errw, "Did you mean:")
		for _, c := range e.Candidates {
			fmt.Fprintf(a.errw, "  %s  %s\n", c.ID, c.Title)
		}
	}
	for _, f := range e.Fix {
		fmt.Fprintf(a.errw, "Try: %s\n", f)
	}
	if e.Kind == core.KindBadInput {
		return exitUsage
	}
	return exitFail
}

func (a *app) usageErr(msg, hint string) int {
	fmt.Fprintf(a.errw, "Error: %s.\n", msg)
	if hint != "" {
		fmt.Fprintln(a.errw, hint)
	}
	return exitUsage
}

// page writes s, through a pager when stdout is a terminal and s is long.
func (a *app) page(s string) {
	if a.oTTY && !a.p.Bools["no-pager"] && strings.Count(s, "\n") > 40 {
		cmd := exec.Command("less", "-FRX")
		cmd.Stdin = strings.NewReader(s)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if cmd.Run() == nil {
			return
		}
	}
	io.WriteString(a.out, s)
}

func (a *app) list() int {
	f, err := spec.Filter(a.p, a.st.Now())
	if err != nil {
		return a.fail(err)
	}
	limit, err := spec.Limit(a.p)
	if err != nil {
		return a.fail(err)
	}
	ts, err := a.st.Query(f)
	if err != nil {
		return a.fail(err)
	}
	total := len(ts)
	if a.p.Str("assignee") == "" && !a.p.Bools["quiet"] && !a.p.Bools["json"] {
		n := 0
		for _, t := range ts {
			if t.Assignee == a.st.User() {
				n++
			}
		}
		fmt.Fprintf(a.errw, "%d tasks match; %d of them are yours (--assignee me).\n", total, n)
	}
	if limit > 0 && total > limit {
		ts = ts[:limit]
	}
	if a.p.Bools["json"] {
		a.json(ts)
	} else if a.p.Bools["quiet"] {
		for _, t := range ts {
			fmt.Fprintln(a.out, t.ID)
		}
	} else if total == 0 {
		fmt.Fprintln(a.errw, "No tasks match.")
	} else {
		var b strings.Builder
		render.Table(&b, ts, a.st.Now())
		a.page(b.String())
	}
	if len(ts) < total {
		fmt.Fprintf(a.errw, "Showing %d of %d tasks. Use --all to see all of them.\n", len(ts), total)
	}
	return exitOK
}

func (a *app) one() (core.Task, int, bool) {
	if len(a.p.Pos) == 0 {
		return core.Task{}, a.usageErr("missing task id", fmt.Sprintf("Usage: tsk %s %s", a.cmd.Name, a.cmd.Args)), false
	}
	t, err := a.st.Get(strings.Join(a.p.Pos, " "))
	if err != nil {
		return t, a.fail(err), false
	}
	return t, 0, true
}

func (a *app) show() int {
	t, code, ok := a.one()
	if !ok {
		return code
	}
	if a.p.Bools["json"] {
		return a.json(t)
	}
	render.Detail(a.out, t, a.st.Now())
	return exitOK
}

func (a *app) search() int {
	if len(a.p.Pos) == 0 {
		return a.usageErr("missing search words", `Usage: tsk search WORDS...  (example: tsk search csv export)`)
	}
	q := strings.Join(a.p.Pos, " ")
	found, err := a.st.Search(q)
	if err != nil {
		return a.fail(err)
	}
	var hits []core.SearchHit
	for _, h := range found {
		if h.Task.Archived && !a.p.Bools["include-archived"] {
			continue
		}
		hits = append(hits, h)
	}
	if a.p.Bools["json"] {
		ts := []core.Task{}
		for _, h := range hits {
			ts = append(ts, h.Task)
		}
		return a.json(ts)
	}
	if len(hits) == 0 {
		fmt.Fprintf(a.errw, "No tasks match %q.\n", q)
		return exitOK
	}
	var b strings.Builder
	for _, h := range hits {
		fmt.Fprintf(&b, "%s  %-7s  %s\n", h.Task.ID, h.Task.Status, h.Task.Title)
		for _, w := range h.Matched {
			for _, c := range h.Task.Comments {
				if strings.Contains(strings.ToLower(c.Text), w) {
					fmt.Fprintf(&b, "    @%s: %s\n", c.Author, c.Text)
					break
				}
			}
			break
		}
	}
	a.page(b.String())
	return exitOK
}

func (a *app) prompt(label string) (string, bool) {
	if !a.inTTY {
		return "", false
	}
	fmt.Fprintf(a.errw, "%s: ", label)
	line, _ := bufio.NewReader(a.stdin).ReadString('\n')
	return strings.TrimSpace(line), true
}

func (a *app) create() int {
	title := a.p.Str("title")
	if title == "" && len(a.p.Pos) > 0 {
		title = strings.Join(a.p.Pos, " ")
	}
	if title == "" {
		v, ok := a.prompt("Title")
		if !ok {
			return a.usageErr("missing title", `Pass it as an argument: tsk create "Fix login redirect"`)
		}
		title = v
	}
	t, _, err := a.st.Create(core.CreateSpec{Title: title, Status: a.p.Str("status"), Assignee: a.p.Str("assignee"),
		Labels: a.p.List("label"), Due: a.p.Str("due"), Body: a.p.Str("body")}, false)
	if err != nil {
		return a.fail(err)
	}
	if a.p.Bools["json"] {
		return a.json(t)
	}
	fmt.Fprintf(a.out, "Created %s %q\n", t.ID, t.Title)
	return exitOK
}

func opt(p *args.Parsed, name string) *string {
	if !p.Has(name) {
		return nil
	}
	v := p.Str(name)
	return &v
}

func (a *app) update() int {
	if len(a.p.Pos) == 0 {
		return a.usageErr("missing task id", "Usage: tsk update ID --status doing")
	}
	if len(a.p.Pos) != 1 {
		return a.usageErr("update accepts exactly one task id", "Usage: tsk update ID --status doing")
	}
	t, err := a.st.Update(a.p.Pos[0], core.Patch{Title: opt(a.p, "title"), Status: opt(a.p, "status"), Assignee: opt(a.p, "assignee"),
		Due: opt(a.p, "due"), Body: opt(a.p, "body"), AddLabels: a.p.List("add-label"), RemoveLabels: a.p.List("remove-label")})
	if err != nil {
		return a.fail(err)
	}
	if a.p.Bools["json"] {
		return a.json(t)
	}
	fmt.Fprintf(a.out, "Updated %s %q\n", t.ID, t.Title)
	fmt.Fprintf(a.errw, "Inspect with: tsk show %s\n", t.ID)
	return exitOK
}

// multi runs fn on each id; a leading VALUE argument is required when
// valueName is set (move STATUS IDS, assign USER IDS).
func (a *app) multi(valueName string, fn func(id, v string) (core.Task, error), verb string) int {
	pos := spec.SplitIDs(a.p.Pos)
	v := ""
	if valueName != "" {
		if len(pos) == 0 {
			return a.usageErr("missing "+strings.ToLower(valueName), fmt.Sprintf("Usage: tsk %s %s", a.cmd.Name, a.cmd.Args))
		}
		v, pos = spec.ValueAndIDs(a.p.Pos)
	}
	if len(pos) == 0 {
		return a.usageErr("missing task id", fmt.Sprintf("Usage: tsk %s %s", a.cmd.Name, a.cmd.Args))
	}
	code := exitOK
	var done []core.Task
	for _, id := range pos {
		t, err := fn(id, v)
		if err != nil {
			code = a.fail(err)
			continue
		}
		done = append(done, t)
		if !a.p.Bools["json"] {
			fmt.Fprintf(a.out, "%s %s\n", t.ID, strings.ReplaceAll(verb, "%s", v))
		}
	}
	if a.p.Bools["json"] {
		a.json(done)
	}
	return code
}

func (a *app) comment() int {
	if len(a.p.Pos) == 0 {
		return a.usageErr("missing task id", `Usage: tsk comment ID "text"`)
	}
	text := a.p.Str("message")
	if text != "" && len(a.p.Pos) > 1 {
		return a.usageErr(fmt.Sprintf("comment takes one task id, got %d: %s. Nothing was changed", len(a.p.Pos), strings.Join(a.p.Pos, " ")),
			`Run it once per task: tsk comment ID -m "text"`)
	}
	if text == "" {
		text = strings.Join(a.p.Pos[1:], " ")
	}
	if text == "" {
		v, ok := a.prompt("Comment")
		if !ok {
			return a.usageErr("missing comment text", `Pass it as an argument: tsk comment ID "text"`)
		}
		text = v
	}
	t, added, err := a.st.Comment(a.p.Pos[0], text, a.p.Bools["allow-duplicate"])
	if err != nil {
		return a.fail(err)
	}
	if !added {
		fmt.Fprintf(a.errw, "You just posted this comment on %s. Nothing was added. Use --allow-duplicate to post it again.\n", t.ID)
		if !a.p.Bools["json"] {
			return exitOK
		}
	}
	if a.p.Bools["json"] {
		return a.json(t)
	}
	fmt.Fprintf(a.out, "Commented on %s\n", t.ID)
	return exitOK
}

func (a *app) delete() int {
	ids := spec.SplitIDs(a.p.Pos)
	if len(ids) == 0 {
		return a.usageErr("missing task id", "Usage: tsk delete ID...")
	}
	var ts []core.Task
	for _, id := range ids {
		t, err := a.st.Get(id)
		if err != nil {
			return a.fail(err)
		}
		ts = append(ts, t)
	}
	if !a.p.Bools["force"] && !a.p.Bools["yes"] {
		if !a.inTTY {
			fmt.Fprintf(a.errw, "Error: refusing to delete %d task(s) without confirmation.\nRe-run with --force to delete them.\n", len(ts))
			return exitFail
		}
		for _, t := range ts {
			fmt.Fprintf(a.errw, "  %s  %s\n", t.ID, t.Title)
		}
		ans, _ := a.prompt(fmt.Sprintf("Delete these %d task(s) permanently? [y/N]", len(ts)))
		if ans != "y" && ans != "yes" {
			fmt.Fprintln(a.errw, "Nothing deleted.")
			return exitFail
		}
	}
	deleted := []string{}
	for _, t := range ts {
		if _, err := a.st.Delete(t.ID, true); err != nil {
			return a.fail(err)
		}
		deleted = append(deleted, t.ID)
		if !a.p.Bools["json"] {
			fmt.Fprintf(a.out, "Deleted %s %q\n", t.ID, t.Title)
		}
	}
	if a.p.Bools["json"] {
		return a.json(map[string]any{"deleted": deleted})
	}
	return exitOK
}

func (a *app) activity() int {
	f, err := spec.Filter(a.p, a.st.Now())
	if err != nil {
		return a.fail(err)
	}
	evs, err := a.st.Activity(f.ModifiedAfter, a.p.Str("assignee"), a.p.Str("id"))
	if err != nil {
		return a.fail(err)
	}
	evs = a.st.ByActor(evs, a.p.Str("actor"))
	limit, err := spec.Limit(a.p)
	if err != nil {
		return a.fail(err)
	}
	total := len(evs)
	if limit > 0 && total > limit {
		evs = evs[total-limit:]
	}
	if a.p.Bools["json"] {
		a.json(evs)
	} else if total == 0 {
		fmt.Fprintln(a.errw, "No changes match.")
	} else {
		var b strings.Builder
		render.Events(&b, evs)
		a.page(b.String())
	}
	if len(evs) < total {
		fmt.Fprintf(a.errw, "Showing the latest %d of %d changes. Use --all to see all of them.\n", len(evs), total)
	}
	return exitOK
}

func (a *app) usage(w io.Writer) {
	fmt.Fprint(w, "tsk - a task board kept as Markdown files\n")
	if c, err := core.OpenConfig(a.cwd); err == nil {
		fmt.Fprintf(w, "You are %s (\"me\" in filters). Today is %s.\n", c.User, c.Now().Format("Monday 2006-01-02"))
	}
	fmt.Fprint(w, `
Examples:
  tsk list --assignee me            your tasks
  tsk list --assignee me --overdue  your overdue tasks
  tsk show T-0012                   one task with comments
  tsk search csv export             find tasks by words
  tsk create "Fix login" --label auth
  tsk move done T-0012              change status

Commands:
`)
	for _, c := range spec.Commands {
		if c.AgentOnly {
			continue
		}
		fmt.Fprintf(w, "  %-10s %s\n", c.Name, c.Summary)
	}
	fmt.Fprint(w, "\nRun 'tsk help COMMAND' for a command's flags. Add --json to any command for JSON output.\n")
}

func (a *app) cmdHelp(c *spec.Command) {
	fmt.Fprintf(a.out, "%s\n\nUsage: tsk %s %s\n", c.Summary, c.Name, c.Args)
	if len(c.Examples) > 0 {
		fmt.Fprintln(a.out, "\nExamples:")
		for _, e := range c.Examples {
			fmt.Fprintf(a.out, "  %s\n", e)
		}
	}
	fl := append(append([]args.Flag{}, c.Flags...), globalFlags...)
	fmt.Fprintf(a.out, "\nFlags:\n%s", args.Usage(fl))
	if f := spec.JSONFields(c.Name); f != "" {
		fmt.Fprintf(a.out, "\nJSON fields (--json): %s\n", f)
	}
}
