// Package agent is the front-end built from LangChain's "Building a CLI for
// coding agents": JSON by default when piped, one output shape, --jq on every
// command, typed exit codes, errors that name the fix, hidden aliases for
// guessed names, --if-not-exists, --yes for deletes, cursor pagination with an
// incomplete-result notice on stderr, composite commands, docs and raw.
package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/itchyny/gojq"

	"github.com/KakkoiDev/clai/core"
	"github.com/KakkoiDev/clai/internal/args"
	"github.com/KakkoiDev/clai/internal/render"
	"github.com/KakkoiDev/clai/internal/spec"
)

// Exit codes: one per kind of failure.
const (
	exitOK          = 0
	exitBadInput    = 1
	exitNotFound    = 3
	exitConflict    = 4
	exitTimeout     = 5
	exitUnavailable = 6
)

var kindExit = map[core.Kind]int{
	core.KindBadInput: exitBadInput, core.KindConfirmation: exitBadInput, core.KindNotFound: exitNotFound,
	core.KindConflict: exitConflict, core.KindTimeout: exitTimeout, core.KindUnavailable: exitUnavailable,
}

type app struct {
	out, errw io.Writer
	oTTY      bool
	cwd       string
	cmd       *spec.Command
	p         *args.Parsed
	st        *core.Store
	jq        *gojq.Code
	format    string
	argv      []string
}

var globalFlags = []args.Flag{
	{Name: "format", Aliases: []string{"output", "o"}, Value: "json|table", Help: "output format (default json when piped, table on a terminal)"},
	{Name: "json", Bool: true, Help: "same as --format json"},
	{Name: "jq", Value: "EXPR", Help: "filter the JSON output with a jq expression (checked before running)"},
	{Name: "yes", Short: "y", Bool: true, Aliases: []string{"force", "confirm", "f"}, Help: "confirm a destructive operation"},
	{Name: "if-not-exists", Bool: true, Aliases: []string{"idempotent", "if-missing"}, Help: "create: return the existing task instead of a conflict"},
	{Name: "cursor", Aliases: []string{"offset", "page", "after-cursor"}, Value: "CURSOR", Help: "continue a list from the cursor of the previous page"},
	{Name: "full", Bool: true, Aliases: []string{"verbose", "detail", "details"}, Help: "include body and comments in list output"},
	{Name: "help", Short: "h", Bool: true, Help: "show help"},
}

// Features lists the v3 changes compiled in: guide, end, dryrun, confirm, me, hint, onearg, manyc, manyu, topics, outfile, or all.
// Set per binary with -ldflags "-X github.com/KakkoiDev/clai/agent.Features=guide".
var Features = "all"

func on(f string) bool {
	if Features == "all" {
		return true
	}
	for _, x := range strings.Split(Features, ",") {
		if x == f {
			return true
		}
	}
	return false
}

// writes are the commands that accept --dry-run: the store records the events instead of writing.
var writes = map[string]bool{"create": true, "update": true, "move": true, "assign": true, "comment": true,
	"archive": true, "unarchive": true, "delete": true, "bulk": true}

var dryRunFlag = args.Flag{Name: "dry-run", Bool: true, Aliases: []string{"preview", "what-if"}, Help: "show exactly what would change; write nothing"}

// flagsFor is the command's own flags, the flags compiled in for it, and the global flags.
func flagsFor(c *spec.Command) []args.Flag {
	fl := append([]args.Flag{}, c.Flags...)
	if on("dryrun") && writes[c.Name] && c.Name != "bulk" {
		fl = append(fl, dryRunFlag)
	}
	if on("topics") && c.Name == "docs" {
		fl = append(fl, indexFlag)
	}
	if !on("outfile") {
		return append(fl, globalFlags...)
	}
	if reads[c.Name] {
		fl = append(fl, outputFlag)
	}
	// --output names a file here, so it is no longer another name for --format.
	for _, g := range globalFlags {
		if g.Name == "format" {
			g.Aliases = nil
		}
		fl = append(fl, g)
	}
	return fl
}

func Main() int {
	cwd, _ := os.Getwd()
	a := &app{out: os.Stdout, errw: os.Stderr, oTTY: render.IsTTY(os.Stdout), cwd: cwd}
	return a.run(os.Args[1:])
}

type errBody struct {
	Kind    string   `json:"kind"`
	Message string   `json:"message"`
	Fix     []string `json:"fix,omitempty"`
	DidYou  []string `json:"did_you_mean,omitempty"`
	Matches []lean   `json:"candidates,omitempty"`
	Exist   *lean    `json:"existing,omitempty"`
	Next    string   `json:"next,omitempty"`
}

const guideHint = "tsk guide (common jobs, one command each)"

func hintOn() bool { return on("hint") && on("guide") }

// errOut writes {"error": {...}} to stderr and returns the typed exit code.
func (a *app) errOut(kind core.Kind, msg string, fix []string, didYou []string, cands []core.Task, existing *core.Task) int {
	b := errBody{Kind: string(kind), Message: msg, Fix: fix, DidYou: didYou}
	if hintOn() {
		b.Next = guideHint
	}
	for _, c := range cands {
		b.Matches = append(b.Matches, toLean(c))
	}
	if existing != nil {
		l := toLean(*existing)
		b.Exist = &l
	}
	json.NewEncoder(a.errw).Encode(map[string]any{"error": b})
	return kindExit[kind]
}

func (a *app) fail(err error) int {
	e := core.AsError(err)
	fix := e.Fix
	msg := e.Msg
	switch e.Kind {
	case core.KindNotFound:
		if len(e.Candidates) > 0 {
			msg += "; see candidates, then retry with the right id"
		}
		fix = append(fix, "tsk list --text WORD")
	case core.KindTimeout:
		msg += ". Do not blindly retry: check whether the write landed first"
		fix = []string{"tsk list --text \"<title words>\"", "tsk create ... --if-not-exists  (safe retry: returns the existing task if the first write landed)"}
	case core.KindConflict:
		if e.Existing != nil {
			fix = []string{"tsk show " + e.Existing.ID, "add --if-not-exists to reuse the existing task"}
		}
	}
	return a.errOut(e.Kind, msg, fix, nil, e.Candidates, e.Existing)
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
	a.argv = argv
	if len(argv) == 0 || argv[0] == "--help" || argv[0] == "-h" {
		a.usage()
		return exitOK
	}
	if argv[0] == "--version" {
		fmt.Fprintln(a.out, "tsk 1.0.0")
		return exitOK
	}
	if rw, ok := spec.Rewrite(argv); ok {
		argv = rw
		a.argv = argv
	}
	name := argv[0]
	cmd, ok := spec.Lookup(name, true)
	if ok && cmd.Name == "guide" && !on("guide") {
		ok = false
	}
	if !ok {
		names := []string{}
		for _, n := range spec.Names(true) {
			if n != "guide" || on("guide") {
				names = append(names, n)
			}
		}
		return a.errOut(core.KindBadInput, fmt.Sprintf("unknown command %q", name),
			[]string{"tsk help", "tsk docs agents"}, args.Closest(name, names, 2), nil, nil)
	}
	a.cmd = cmd
	p, err := args.Parse(argv[1:], flagsFor(cmd), true)
	if err != nil {
		if e, ok := err.(*args.UnknownFlagError); ok {
			var dy []string
			for _, s := range e.Suggest {
				dy = append(dy, "--"+s)
			}
			return a.errOut(core.KindBadInput, fmt.Sprintf("unknown flag %s for 'tsk %s'", e.Flag, cmd.Name),
				[]string{"tsk help " + cmd.Name}, dy, nil, nil)
		}
		return a.errOut(core.KindBadInput, err.Error(), []string{"tsk help " + cmd.Name}, nil, nil, nil)
	}
	a.p = p
	a.format = p.Str("format")
	if p.Bools["json"] {
		a.format = "json"
	}
	if a.format == "" {
		a.format = map[bool]string{true: "table", false: "json"}[a.oTTY]
	}
	if a.format != "json" && a.format != "table" {
		return a.errOut(core.KindBadInput, fmt.Sprintf("invalid --format %q", a.format), []string{"use --format json or --format table"}, nil, nil, nil)
	}
	if expr := p.Str("jq"); p.Has("jq") {
		q, err := gojq.Parse(expr)
		if err == nil {
			a.jq, err = gojq.Compile(q)
		}
		if err != nil {
			return a.errOut(core.KindBadInput, "invalid --jq expression: "+err.Error(), []string{"check the jq syntax; nothing was run"}, nil, nil, nil)
		}
		a.format = "json"
	}
	if p.Bools["help"] || cmd.Name == "help" {
		if cmd.Name == "help" {
			if err := spec.ValidateArgs(cmd, p); err != nil {
				return a.fail(err)
			}
		}
		if cmd.Name == "help" && len(p.Pos) > 0 {
			if c, ok := spec.Lookup(p.Pos[0], true); ok {
				a.cmdHelp(c)
				return exitOK
			}
			return a.errOut(core.KindBadInput, fmt.Sprintf("unknown command %q", p.Pos[0]), []string{"tsk help"}, args.Closest(p.Pos[0], spec.Names(true), 2), nil, nil)
		}
		if cmd.Name == "help" {
			a.usage()
		} else {
			a.cmdHelp(cmd)
		}
		return exitOK
	}
	if err := spec.ValidateArgs(cmd, p); err != nil {
		return a.fail(err)
	}
	if cmd.Name == "docs" {
		switch {
		case len(p.Pos) == 2 && !on("topics"):
			return a.fail(core.Errf(core.KindBadInput, "unexpected arguments for 'tsk docs'; run 'tsk help docs' for usage"))
		case len(p.Pos) == 2:
			return a.docsTopic(p.Pos[1])
		case p.Bools["index"]:
			a.docsIndex()
		default:
			a.docs()
		}
		return exitOK
	}
	if cmd.Name == "guide" {
		fmt.Fprint(a.out, guideText())
		return exitOK
	}
	if cmd.Name == "init" {
		if _, err := core.Init(a.cwd, os.Getenv("USER")); err != nil {
			return a.fail(err)
		}
		return a.emit(map[string]string{"workspace": a.cwd + "/" + core.DirName})
	}
	st, err := core.Open(a.cwd)
	if err != nil {
		return a.fail(err)
	}
	a.st = st
	if on("dryrun") && writes[cmd.Name] && p.Bools["dry-run"] {
		st.DryRun = true
		out := a.out
		a.out = io.Discard
		code := a.dispatch()
		a.out = out
		if code != exitOK {
			return code
		}
		return a.preview()
	}
	if p.Has("output") {
		return a.toFile(p.Str("output"))
	}
	return a.dispatch()
}

func (a *app) dispatch() int {
	st, p := a.st, a.p
	switch a.cmd.Name {
	case "list":
		return a.list()
	case "show":
		if len(p.Pos) == 0 {
			return a.missing("task id", "tsk show T-0012")
		}
		t, err := st.Get(strings.Join(p.Pos, " "))
		if err != nil {
			return a.fail(err)
		}
		return a.emit(t)
	case "search":
		return a.search()
	case "create":
		return a.create()
	case "update":
		return a.update()
	case "move":
		return a.multi("status", func(id, v string) (core.Task, error) { return st.Update(id, core.Patch{Status: &v}) })
	case "assign":
		return a.multi("user", func(id, v string) (core.Task, error) { return st.Update(id, core.Patch{Assignee: &v}) })
	case "comment":
		return a.comment()
	case "archive":
		yes := true
		return a.multi("", func(id, _ string) (core.Task, error) { return st.Update(id, core.Patch{Archived: &yes}) })
	case "unarchive":
		no := false
		return a.multi("", func(id, _ string) (core.Task, error) { return st.Update(id, core.Patch{Archived: &no}) })
	case "delete":
		return a.delete(spec.SplitIDs(p.Pos))
	case "activity":
		return a.activity()
	case "export":
		f := core.Filter{}
		if p.Bools["include-archived"] {
			f.Archived = "include"
		}
		ts, err := st.Query(f)
		if err != nil {
			return a.fail(err)
		}
		return a.emit(ts)
	case "whoami":
		return a.emit(map[string]string{"user": st.User(), "today": st.Now().Format("2006-01-02"), "weekday": st.Now().Weekday().String()})
	case "triage":
		return a.triage()
	case "standup":
		return a.standup()
	case "cleanup":
		return a.cleanup()
	case "bulk":
		return a.bulk()
	case "raw":
		return a.raw()
	}
	return exitOK
}

func (a *app) missing(what, example string) int {
	return a.errOut(core.KindBadInput, "missing "+what, []string{example, "tsk help " + a.cmd.Name}, nil, nil, nil)
}

// emit writes v as JSON (optionally through --jq) or as a table.
func (a *app) emit(v any) int {
	if a.format == "table" {
		switch x := v.(type) {
		case []lean:
			ts := make([]core.Task, len(x))
			for i, l := range x {
				ts[i] = core.Task{ID: l.ID, Title: l.Title, Status: l.Status, Assignee: l.Assignee, Labels: l.Labels, Due: l.Due, Archived: l.Archived}
			}
			render.Table(a.out, ts, a.st.Now())
			return exitOK
		case []core.Task:
			render.Table(a.out, x, a.st.Now())
			return exitOK
		case core.Task:
			render.Detail(a.out, x, a.st.Now())
			return exitOK
		case []core.Event:
			render.Events(a.out, x)
			return exitOK
		}
	}
	if a.jq != nil {
		b, _ := json.Marshal(v)
		var data any
		json.Unmarshal(b, &data)
		if unknown, known := unknownFields(a.p.Str("jq"), data); len(unknown) > 0 {
			a.notice(map[string]any{"unknown_fields": unknown, "fields": known,
				"message": "these fields are absent from the objects at a checked path; --jq reads missing fields as null"})
		}
		iter := a.jq.RunWithContext(context.Background(), data)
		enc := json.NewEncoder(a.out)
		for {
			r, ok := iter.Next()
			if !ok {
				break
			}
			if err, ok := r.(error); ok {
				return a.errOut(core.KindBadInput, "--jq failed: "+err.Error(), nil, nil, nil, nil)
			}
			enc.Encode(r)
		}
		return exitOK
	}
	if b, ok := lines(v); ok {
		a.out.Write(b)
		return exitOK
	}
	enc := json.NewEncoder(a.out)
	enc.SetIndent("", "  ")
	enc.Encode(v)
	return exitOK
}

// unknownFields conservatively checks direct field paths, pipes and object projections.
// Unsupported jq constructs are skipped: this is advisory, never a schema error.
func unknownFields(expr string, data any) (unknown, known []string) {
	q, err := gojq.Parse(expr)
	if err != nil {
		return
	}
	missing, keys := map[string]bool{}, map[string]bool{}
	var visit func(*gojq.Query, []any) []any
	field := func(in []any, name string) []any {
		out := []any{}
		found, objects := false, false
		for _, v := range in {
			if m, ok := v.(map[string]any); ok {
				objects = true
				for k := range m {
					keys[k] = true
				}
				if x, ok := m[name]; ok {
					found = true
					out = append(out, x)
				}
			}
		}
		if objects && !found {
			missing[name] = true
		}
		return out
	}
	visit = func(q *gojq.Query, in []any) []any {
		if q == nil {
			return nil
		}
		if q.Op == gojq.OpPipe {
			return visit(q.Right, visit(q.Left, in))
		}
		if q.Op == gojq.OpComma || q.Op == gojq.OpAlt {
			return append(visit(q.Left, in), visit(q.Right, in)...)
		}
		t := q.Term
		if t == nil {
			return nil
		}
		out := in
		switch t.Type {
		case gojq.TermTypeIdentity:
		case gojq.TermTypeIndex:
			if t.Index.Name == "" {
				return nil
			}
			out = field(out, t.Index.Name)
		case gojq.TermTypeQuery:
			out = visit(t.Query, in)
		case gojq.TermTypeObject:
			out = nil
			for _, v := range in {
				obj := map[string]any{}
				for _, kv := range t.Object.KeyVals {
					key := kv.Key
					if key == "" && kv.KeyString != nil && kv.KeyString.Queries == nil {
						key = kv.KeyString.Str
					}
					if key == "" {
						return nil
					}
					var vals []any
					if kv.Val == nil {
						vals = field([]any{v}, key)
					} else {
						vals = visit(kv.Val, []any{v})
					}
					if len(vals) > 0 {
						obj[key] = vals[0]
					}
				}
				out = append(out, obj)
			}
		default:
			return nil
		}
		for _, suffix := range t.SuffixList {
			switch {
			case suffix.Index != nil && suffix.Index.Name != "":
				out = field(out, suffix.Index.Name)
			case suffix.Iter:
				next := []any{}
				for _, v := range out {
					if xs, ok := v.([]any); ok {
						next = append(next, xs...)
					}
				}
				out = next
			case suffix.Optional:
			default:
				return nil
			}
		}
		return out
	}
	visit(q, []any{data})
	for k := range missing {
		unknown = append(unknown, k)
	}
	for k := range keys {
		known = append(known, k)
	}
	sort.Strings(unknown)
	sort.Strings(known)
	return
}

// lines renders a list one element per line, and a listPage as its header
// fields on the first line followed by its items one per line, so that
// `head` and `grep` keep whole records and the total.
func lines(v any) ([]byte, bool) {
	var hdr, tail []byte
	var items any = v
	if pg, ok := v.(listPage); ok {
		h, _ := json.Marshal(struct {
			You      string `json:"you,omitempty"`
			Yours    *int   `json:"yours,omitempty"`
			Today    string `json:"today,omitempty"`
			Total    int    `json:"total"`
			Returned int    `json:"returned"`
			Next     string `json:"next,omitempty"`
		}{pg.You, pg.Yours, pg.Today, pg.Total, pg.Returned, pg.Next})
		hdr, items = h[:len(h)-1], pg.Items
		if pg.End != nil {
			e, _ := json.Marshal(pg.End)
			tail = append([]byte(`,"end":`), e...)
		}
	}
	b, err := json.Marshal(items)
	if err != nil {
		return nil, false
	}
	var raw []json.RawMessage
	if json.Unmarshal(b, &raw) != nil {
		return nil, false
	}
	var out bytes.Buffer
	if hdr != nil {
		out.Write(hdr)
		out.WriteString(`,"items":[`)
	} else {
		out.WriteString("[")
	}
	for i, r := range raw {
		if i > 0 {
			out.WriteString(",")
		}
		out.WriteString("\n")
		out.Write(r)
	}
	if len(raw) > 0 {
		out.WriteString("\n")
	}
	out.WriteString("]")
	out.Write(tail)
	if hdr != nil {
		out.WriteString("}")
	}
	out.WriteString("\n")
	return out.Bytes(), true
}

// listPage is the list response: the total is in the data, on the first line.
type listPage struct {
	You      string   `json:"you,omitempty"`
	Yours    *int     `json:"yours,omitempty"`
	Today    string   `json:"today,omitempty"`
	Total    int      `json:"total"`
	Returned int      `json:"returned"`
	Next     string   `json:"next,omitempty"`
	Items    any      `json:"items"`
	End      *pageEnd `json:"end,omitempty"`
}

// pageEnd repeats the totals after the last item, with the likely next command, for readers of the tail.
type pageEnd struct {
	Total    int    `json:"total"`
	Returned int    `json:"returned"`
	Next     string `json:"next"`
}

func endOf(total int, ids []string, more string) *pageEnd {
	e := &pageEnd{Total: total, Returned: len(ids), Next: more}
	switch {
	case more != "":
	case total == 0:
		e.Next = "no match: loosen the filters, or try tsk search WORDS"
	case total == 1:
		e.Next = "tsk show " + ids[0]
	default:
		e.Next = "tsk show ID for one task's body and comments"
	}
	return e
}

// notice writes a JSON notice to stderr; stdout stays pure data.
func (a *app) notice(v map[string]any) {
	json.NewEncoder(a.errw).Encode(map[string]any{"notice": v})
}

// lean is the default list shape: no body, no comments.
type lean struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Status   string   `json:"status"`
	Assignee string   `json:"assignee"`
	Labels   []string `json:"labels"`
	Due      string   `json:"due"`
	Archived bool     `json:"archived,omitempty"`
}

func toLean(t core.Task) lean {
	return lean{ID: t.ID, Title: t.Title, Status: t.Status, Assignee: t.Assignee, Labels: t.Labels, Due: t.Due, Archived: t.Archived}
}

func leans(ts []core.Task) []lean {
	out := make([]lean, 0, len(ts))
	for _, t := range ts {
		out = append(out, toLean(t))
	}
	return out
}

func (a *app) page(n int, total int, start int) {
	if start+n < total {
		next := start + n
		cmd := a.cmdLine()
		a.notice(map[string]any{"incomplete": true, "returned": n, "total": total, "next_cursor": strconv.Itoa(next),
			"next": cmd + " --cursor " + strconv.Itoa(next), "all": "add --all to get every result in one call"})
	}
}

func shellQuote(s string) string {
	if s != "" && strings.IndexFunc(s, func(r rune) bool {
		return !(r == '-' || r == '_' || r == '.' || r == '=' || r == ',' || r == ':' || r == '/' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z')
	}) < 0 {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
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
	start := 0
	if c := a.p.Str("cursor"); c != "" {
		start, err = strconv.Atoi(c)
		if err != nil || start < 0 {
			return a.errOut(core.KindBadInput, fmt.Sprintf("invalid --cursor %q", c), []string{"use the next_cursor value from the previous notice"}, nil, nil, nil)
		}
	}
	total := len(ts)
	var yours *int
	if a.p.Str("assignee") == "" {
		n := 0
		for _, t := range ts {
			if t.Assignee == a.st.User() {
				n++
			}
		}
		yours = &n
	}
	if start > total {
		start = total
	}
	ts = ts[start:]
	if limit > 0 && len(ts) > limit {
		ts = ts[:limit]
	}
	if a.p.Bools["quiet"] && a.jq == nil && a.p.Str("format") == "" && !a.p.Bools["json"] {
		for _, t := range ts {
			fmt.Fprintln(a.out, t.ID)
		}
		a.page(len(ts), total, start)
		return exitOK
	}
	var items any = leans(ts)
	if a.p.Bools["quiet"] {
		items = ids(ts)
	} else if a.p.Bools["full"] {
		items = ts
	}
	if a.format == "table" {
		a.emit(items)
		a.page(len(ts), total, start)
		return exitOK
	}
	pg := listPage{Total: total, Returned: len(ts), Items: items, Yours: yours}
	if start+len(ts) < total {
		pg.Next = a.cmdLine() + " --all --cursor " + strconv.Itoa(start+len(ts))
	}
	if on("end") {
		pg.End = endOf(total, ids(ts), pg.Next)
	}
	if on("me") {
		pg.You, pg.Today = a.st.User(), a.st.Now().Format("2006-01-02 Monday")
	}
	return a.emit(pg)
}

func (a *app) cmdLine() string {
	cmd := "tsk " + a.cmd.Name
	for _, s := range a.argv[1:] {
		cmd += " " + shellQuote(s)
	}
	return cmd
}

type searchHit struct {
	lean
	Matched  []string       `json:"matched"`
	Comments []core.Comment `json:"matching_comments,omitempty"`
}

func (a *app) search() int {
	if len(a.p.Pos) == 0 {
		return a.missing("search words", "tsk search csv export")
	}
	found, err := a.st.Search(strings.Join(a.p.Pos, " "))
	if err != nil {
		return a.fail(err)
	}
	out := []searchHit{}
	for _, h := range found {
		if h.Task.Archived && !a.p.Bools["include-archived"] {
			continue
		}
		sh := searchHit{lean: toLean(h.Task), Matched: h.Matched}
		for _, c := range h.Task.Comments {
			for _, w := range h.Matched {
				if strings.Contains(strings.ToLower(c.Author+" "+c.Text), w) {
					sh.Comments = append(sh.Comments, c)
					break
				}
			}
		}
		out = append(out, sh)
	}
	if !on("end") {
		return a.emit(out)
	}
	hit := []string{}
	for _, h := range out {
		hit = append(hit, h.ID)
	}
	return a.emit(listPage{Total: len(out), Returned: len(out), Items: out, End: endOf(len(out), hit, "")})
}

func (a *app) create() int {
	title := a.p.Str("title")
	if title == "" && len(a.p.Pos) > 0 {
		title = strings.Join(a.p.Pos, " ")
	}
	if title == "" {
		return a.missing("title", `tsk create "Fix login redirect" --assignee bob --label auth`)
	}
	t, created, err := a.st.Create(core.CreateSpec{Title: title, Status: a.p.Str("status"), Assignee: a.p.Str("assignee"),
		Labels: a.p.List("label"), Due: a.p.Str("due"), Body: a.p.Str("body")}, a.p.Bools["if-not-exists"])
	if err != nil {
		return a.fail(err)
	}
	if !created {
		a.notice(map[string]any{"existing": true, "id": t.ID, "message": "a task with this title already exists; nothing was created"})
	}
	return a.emit(t)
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
		return a.missing("task id", "tsk update T-0012 --status doing")
	}
	patch := core.Patch{Title: opt(a.p, "title"), Status: opt(a.p, "status"), Assignee: opt(a.p, "assignee"),
		Due: opt(a.p, "due"), Body: opt(a.p, "body"), AddLabels: a.p.List("add-label"), RemoveLabels: a.p.List("remove-label")}
	if on("manyu") {
		return a.multi("", func(id, _ string) (core.Task, error) { return a.st.Update(id, patch) })
	}
	t, err := a.st.Update(a.p.Pos[0], patch)
	if err != nil {
		return a.fail(err)
	}
	a.notice(map[string]any{"inspect": "tsk show " + t.ID, "message": "inspect the saved task against your request"})
	return a.emit(t)
}

// multi applies fn to each id. With a value (move STATUS, assign USER) the
// value comes first; the agent front-end also accepts it after the ids when
// the first argument is an id.
func (a *app) multi(value string, fn func(id, v string) (core.Task, error)) int {
	if code, stop := a.refuseJoined(); stop {
		return code
	}
	pos := spec.SplitIDs(a.p.Pos)
	v := ""
	if value != "" {
		v, pos = spec.ValueAndIDs(a.p.Pos)
		if len(pos) == 0 {
			return a.missing(value+" and task id", fmt.Sprintf("tsk %s %s", a.cmd.Name, a.cmd.Args))
		}
	} else if len(pos) == 0 {
		return a.missing("task id", fmt.Sprintf("tsk %s T-0012", a.cmd.Name))
	}
	if len(pos) > 1 {
		var ts []core.Task
		for _, id := range pos {
			t, err := a.st.Get(id)
			if err != nil {
				return a.fail(err)
			}
			ts = append(ts, t)
		}
		if code, stop := a.confirmFirst(ts); stop {
			return code
		}
	}
	var done []core.Task
	for _, id := range pos {
		t, err := fn(id, v)
		if err != nil {
			if len(done) > 0 {
				a.notice(map[string]any{"partial": true, "done": ids(done), "failed_at": id})
			}
			return a.fail(err)
		}
		done = append(done, t)
	}
	return a.emit(leans(done))
}

// refuseJoined stops a write whose argument holds several space-separated ids ("T-2 T-1"): a shell that did not
// split a variable. Newline-separated ids (from tsk list -q) are left to SplitIDs.
func (a *app) refuseJoined() (int, bool) {
	if !on("onearg") {
		return 0, false
	}
	for _, arg := range a.p.Pos {
		if strings.Contains(arg, "\n") || len(spec.SplitIDs([]string{arg})) < 2 {
			continue
		}
		return a.errOut(core.KindBadInput,
			fmt.Sprintf("argument %q holds %d task ids in one word; your shell did not split it. Nothing was changed. Pass each id as its own argument", arg, len(strings.Fields(arg))),
			[]string{"tsk " + a.cmd.Name + " " + strings.Join(spec.SplitIDs(a.p.Pos), " ")}, nil, nil, nil), true
	}
	return 0, false
}

// confirmFirst stops a write that would touch several tasks until --yes, echoing the tasks it matched.
func (a *app) confirmFirst(ts []core.Task) (int, bool) {
	if !on("confirm") || len(ts) < 2 || a.p.Bools["yes"] || a.st.DryRun {
		return 0, false
	}
	return a.errOut(core.KindConfirmation,
		fmt.Sprintf("'%s' would change %d tasks: %s. Nothing was changed. Check that these are exactly the tasks the user asked for, then re-run with --yes", a.cmdLine(), len(ts), strings.Join(ids(ts), " ")),
		[]string{a.cmdLine() + " --yes"}, nil, ts, nil), true
}

func ids(ts []core.Task) []string {
	out := []string{}
	for _, t := range ts {
		out = append(out, t.ID)
	}
	return out
}

func (a *app) comment() int {
	if len(a.p.Pos) == 0 {
		return a.missing("task id", `tsk comment T-0012 "text"`)
	}
	text := a.p.Str("message")
	if on("manyc") && text != "" {
		return a.multi("", func(id, _ string) (core.Task, error) { return a.st.Comment(id, text) })
	}
	if text == "" {
		text = strings.Join(a.p.Pos[1:], " ")
	}
	if text == "" {
		return a.missing("comment text", `tsk comment T-0012 "text"`)
	}
	t, err := a.st.Comment(a.p.Pos[0], text)
	if err != nil {
		return a.fail(err)
	}
	return a.emit(t)
}

func (a *app) delete(refs []string) int {
	if len(refs) == 0 {
		return a.missing("task id", "tsk delete T-0012 --yes")
	}
	var ts []core.Task
	for _, r := range refs {
		t, err := a.st.Get(r)
		if err != nil {
			return a.fail(err)
		}
		ts = append(ts, t)
	}
	if !a.p.Bools["yes"] && !a.st.DryRun {
		return a.errOut(core.KindConfirmation,
			fmt.Sprintf("refusing to delete %d task(s) without --yes. Deletion is permanent: confirm with the user first, then re-run with --yes", len(ts)),
			[]string{"tsk delete " + strings.Join(ids(ts), " ") + " --yes"}, nil, ts, nil)
	}
	for _, t := range ts {
		if _, err := a.st.Delete(t.ID, true); err != nil {
			return a.fail(err)
		}
	}
	return a.emit(map[string]any{"deleted": ids(ts)})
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
	if total > 50 && a.p.Str("actor") == "" && a.p.Str("id") == "" && a.p.Str("assignee") == "" {
		people := map[string]bool{}
		for _, e := range evs {
			people[e.Actor] = true
		}
		a.notice(map[string]any{"changes": total, "people": len(people),
			"narrow": "add --actor USER (who made the change), --id ID (one task) or --assignee USER (whose tasks)"})
	}
	more := ""
	if limit > 0 && total > limit {
		evs = evs[total-limit:]
		more = a.cmdLine() + " --all"
		a.notice(map[string]any{"incomplete": true, "returned": limit, "total": total, "all": "add --all to get every change; this page holds the latest ones"})
	}
	if a.format == "table" || !on("end") {
		return a.emit(evs)
	}
	eid := []string{}
	for _, e := range evs {
		eid = append(eid, e.ID)
	}
	return a.emit(listPage{Total: total, Returned: len(evs), Next: more, Items: evs, End: endOf(total, eid, more)})
}

// --- composite commands ---

type mentionFix struct {
	lean
	Mentioned []string `json:"mentioned"`
	Body      []string `json:"mentioned_in_body"`
	Comments  []string `json:"mentioned_in_comments"`
	Fix       []string `json:"fix"`
}

func (a *app) triage() int {
	user := a.p.Str("assignee")
	if user == "" {
		user = "me"
	}
	mine, _ := a.st.Query(core.Filter{Assignee: user, Status: []string{"todo", "doing", "blocked"}})
	overdue, _ := a.st.Query(core.Filter{Overdue: true})
	unassigned, _ := a.st.Query(core.Filter{Assignee: "none"})
	fixes := []mentionFix{}
	for _, t := range unassigned {
		m := t.Mentions()
		if len(m) == 0 || !t.Open() {
			continue
		}
		body := (core.Task{Body: t.Body}).Mentions()
		comments := (core.Task{Comments: t.Comments}).Mentions()
		mf := mentionFix{lean: toLean(t), Mentioned: m, Body: body, Comments: comments}
		if len(m) == 1 {
			mf.Fix = []string{fmt.Sprintf("tsk assign %s %s", m[0], t.ID)}
			if len(body) > 0 && len(comments) == 0 {
				mf.Fix = []string{fmt.Sprintf("tsk show %s  (mentioned only in description: confirm ownership before assigning)", t.ID)}
			}
		} else {
			mf.Fix = []string{fmt.Sprintf("tsk show %s  (several people mentioned: pick one)", t.ID)}
		}
		fixes = append(fixes, mf)
	}
	next := []string{}
	if len(fixes) > 0 {
		next = append(next, "assign each unassigned_with_mentions task with its fix command; add a note with: tsk comment ID \"text\"")
	}
	return a.emit(map[string]any{"user": a.st.Resolve(user), "mine_open": leans(mine), "overdue": leans(overdue),
		"unassigned_with_mentions": fixes, "next": next})
}

type change struct {
	lean
	Changes []core.Event `json:"changes"`
}

func (a *app) standup() int {
	user := a.p.Str("assignee")
	if user == "" {
		user = "me"
	}
	sinceS := a.p.Str("modified-after")
	if sinceS == "" {
		sinceS = "yesterday"
	}
	since, err := core.ParseDate(sinceS, a.st.Now())
	if err != nil {
		return a.fail(err)
	}
	evs, err := a.st.Activity(&since, user, "")
	if err != nil {
		return a.fail(err)
	}
	byID := map[string]*change{}
	var order []string
	for _, e := range evs {
		c, ok := byID[e.ID]
		if !ok {
			t, err := a.st.Get(e.ID)
			if err != nil {
				continue
			}
			c = &change{lean: toLean(t)}
			byID[e.ID] = c
			order = append(order, e.ID)
		}
		c.Changes = append(c.Changes, e)
	}
	sort.Strings(order)
	changed := []change{}
	for _, id := range order {
		changed = append(changed, *byID[id])
	}
	blocked, _ := a.st.Query(core.Filter{Assignee: user, Status: []string{"blocked"}})
	doing, _ := a.st.Query(core.Filter{Assignee: user, Status: []string{"doing"}})
	return a.emit(map[string]any{"user": a.st.Resolve(user), "since": since.Format("2006-01-02"), "changed": changed,
		"blocked": leans(blocked), "in_progress": leans(doing),
		"next": []string{"tsk show ID for details of any task"}})
}

func (a *app) cleanup() int {
	olderS := a.p.Str("older-than")
	if olderS == "" {
		olderS = "30d"
	}
	older, err := core.ParseDate(olderS, a.st.Now())
	if err != nil {
		return a.fail(err)
	}
	archived, _ := a.st.Query(core.Filter{Archived: "only"})
	done, _ := a.st.Query(core.Filter{Status: []string{"done"}})
	var cands []core.Task
	cands = append(cands, archived...)
	for _, t := range done {
		if t.Updated.Before(older) {
			cands = append(cands, t)
		}
	}
	if !a.p.Bools["yes"] || a.p.Bools["dry-run"] {
		return a.emit(map[string]any{"dry_run": true, "candidates": leans(cands),
			"next": []string{"deletion is permanent: confirm the candidate list with the user, then run: tsk cleanup --yes",
				"or archive instead: tsk archive ID..."}})
	}
	for _, t := range cands {
		if _, err := a.st.Delete(t.ID, true); err != nil {
			return a.fail(err)
		}
	}
	return a.emit(map[string]any{"deleted": ids(cands)})
}

func (a *app) bulk() int {
	if len(a.p.Pos) == 0 || a.p.Pos[0] != "update" {
		return a.missing("subcommand update", "tsk bulk update --status doing --overdue --set-status blocked")
	}
	f, err := spec.Filter(a.p, a.st.Now())
	if err != nil {
		return a.fail(err)
	}
	patch := core.Patch{Status: opt(a.p, "set-status"), Assignee: opt(a.p, "set-assignee"), AddLabels: a.p.List("add-label"), RemoveLabels: a.p.List("remove-label")}
	if patch.Empty() {
		return a.missing("a change (--set-status, --set-assignee, --add-label or --remove-label)", "tsk bulk update --overdue --set-status blocked")
	}
	if err := a.st.ValidatePatch(patch); err != nil {
		return a.fail(err)
	}
	ts, err := a.st.Query(f)
	if err != nil {
		return a.fail(err)
	}
	if !on("dryrun") && a.p.Bools["dry-run"] {
		return a.emit(map[string]any{"dry_run": true, "would_update": leans(ts)})
	}
	if code, stop := a.confirmFirst(ts); stop {
		return code
	}
	var done []core.Task
	for _, t := range ts {
		u, err := a.st.Update(t.ID, patch)
		if err != nil {
			if len(done) > 0 {
				a.notice(map[string]any{"partial": true, "done": ids(done), "failed_at": t.ID})
			}
			return a.fail(err)
		}
		done = append(done, u)
	}
	return a.emit(map[string]any{"updated": leans(done)})
}

func (a *app) raw() int {
	p := a.p.Pos
	if len(p) < 3 || (p[0] != "get" && p[0] != "set") || (p[0] == "set" && len(p) < 4) {
		return a.missing("raw get ID FIELD | raw set ID FIELD VALUE", "tsk raw get T-0012 status")
	}
	t, err := a.st.Get(p[1])
	if err != nil {
		return a.fail(err)
	}
	field := p[2]
	if p[0] == "get" {
		b, _ := json.Marshal(t)
		var m map[string]any
		json.Unmarshal(b, &m)
		v, ok := m[field]
		if !ok {
			var keys []string
			for k := range m {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			return a.errOut(core.KindBadInput, fmt.Sprintf("unknown field %q", field), []string{"fields: " + strings.Join(keys, ", ")}, nil, nil, nil)
		}
		return a.emit(v)
	}
	v := strings.Join(p[3:], " ")
	var patch core.Patch
	switch field {
	case "title":
		patch.Title = &v
	case "status":
		patch.Status = &v
	case "assignee":
		patch.Assignee = &v
	case "due":
		patch.Due = &v
	case "body":
		patch.Body = &v
	case "archived":
		b, err := strconv.ParseBool(v)
		if err != nil {
			return a.errOut(core.KindBadInput, "invalid archived value: use true or false", nil, nil, nil, nil)
		}
		patch.Archived = &b
	case "labels":
		patch.RemoveLabels = t.Labels
		patch.AddLabels = []string{v}
	default:
		return a.errOut(core.KindBadInput, fmt.Sprintf("field %q cannot be set", field), []string{"settable: title, status, assignee, due, body, archived, labels"}, nil, nil, nil)
	}
	u, err := a.st.Update(t.ID, patch)
	if err != nil {
		return a.fail(err)
	}
	return a.emit(u)
}

// --- help ---

func (a *app) usage() {
	if on("guide") {
		fmt.Fprint(a.out, "tsk - a task board kept as Markdown files. New here? Run: tsk guide\n")
	} else {
		fmt.Fprint(a.out, "tsk - a task board kept as Markdown files. Output is JSON when piped.\n")
	}
	if c, err := core.OpenConfig(a.cwd); err == nil {
		fmt.Fprintf(a.out, "You are %s (\"me\" in filters). Today is %s.\n", c.User, c.Now().Format("Monday 2006-01-02"))
	}
	fmt.Fprint(a.out, `
Examples:
  tsk list --assignee me            your tasks
  tsk list --assignee me --overdue  your overdue tasks
  tsk show T-0012                   one task with comments
  tsk search csv export             find tasks by words
  tsk create "Fix login" --label auth
  tsk move done T-0012              change status
  tsk triage                        what needs attention, with fix commands

Commands:
`)
	for _, c := range spec.Commands {
		if c.Name == "guide" && !on("guide") {
			continue
		}
		fmt.Fprintf(a.out, "  %-10s %s\n", c.Name, c.Summary)
	}
	ref := "or 'tsk docs agents' for the full reference."
	if on("topics") {
		ref = "or 'tsk docs agents --index' for the basics and one topic per job."
	}
	fmt.Fprint(a.out, "\nRun 'tsk help COMMAND' for flags, "+ref+`
Exit codes: 0 ok, 1 bad input, 3 not found, 4 conflict, 5 timeout, 6 unavailable.
`)
	if hintOn() {
		fmt.Fprintf(a.out, "Next: %s\n", guideHint)
	}
}

func (a *app) cmdHelp(c *spec.Command) {
	fmt.Fprintf(a.out, "%s\n\nUsage: tsk %s %s\n", c.Summary, c.Name, c.Args)
	if on("manyc") && c.Name == "comment" {
		fmt.Fprint(a.out, "       tsk comment ID... -m TEXT   (the same comment on every task, one call)\n")
	}
	if on("manyu") && c.Name == "update" {
		fmt.Fprint(a.out, "       tsk update ID... --due DATE   (the same change on every task, one call)\n")
	}
	if len(c.Examples) > 0 {
		fmt.Fprintln(a.out, "\nExamples:")
		for _, e := range c.Examples {
			fmt.Fprintf(a.out, "  %s\n", e)
		}
	}
	fmt.Fprintf(a.out, "\nFlags:\n%s", args.Usage(flagsFor(c)))
	if f := spec.JSONFields(c.Name); f != "" {
		fmt.Fprintf(a.out, "\nJSON fields: %s\n", f)
	}
	if hintOn() {
		fmt.Fprintf(a.out, "\nNext: %s\n", guideHint)
	}
}

// docs prints a reference generated from the command table of this binary.
func (a *app) docs() {
	fmt.Fprint(a.out, "# tsk reference for agents\n\n")
	fmt.Fprint(a.out, `Output: JSON on stdout when piped; notices and errors are JSON on stderr.
list returns {"total":N,"returned":M,"next":"<command for the rest>","items":[...]}, the
header on the first line and one task per line. Items are lean (no body/comments; add --full).
list stops at 20 by default: when returned < total, run "next" or add --all.
list -q prints ids one per line, never truncated: ids=$(tsk list ... -q).
Errors: {"error":{"kind","message","fix":[commands],"did_you_mean","candidates"}}.
Exit codes: 0 ok, 1 bad input or confirmation required, 3 not found, 4 conflict, 5 timeout, 6 unavailable.
Dates: YYYY-MM-DD, today, yesterday, tomorrow, monday..sunday (most recent), 3d, 2w.
Users: a name, "me" (the current user), or "none" (unassigned).
Deletes need --yes; confirm with the user before passing it.
Creates: --if-not-exists makes a retry safe.
Every command accepts --jq EXPR.

`)
	for _, c := range spec.Commands {
		if c.Name == "docs" || c.Name == "help" || c.Name == "guide" && !on("guide") {
			continue
		}
		a.docsCommand(&c)
	}
	fmt.Fprintf(a.out, "Global flags:\n%s", args.Usage(globalFlags))
	if on("outfile") {
		fmt.Fprintf(a.out, "Read commands:\n%s", args.Usage([]args.Flag{outputFlag}))
	}
}

func (a *app) docsCommand(c *spec.Command) {
	fmt.Fprintf(a.out, "## tsk %s %s\n%s\n", c.Name, c.Args, c.Summary)
	for _, e := range c.Examples {
		fmt.Fprintf(a.out, "  e.g. %s\n", e)
	}
	if len(c.Flags) > 0 {
		fmt.Fprint(a.out, args.Usage(c.Flags))
	}
	fmt.Fprintln(a.out)
}

// preview prints the events a --dry-run collected, one per line, and the command that would apply them.
func (a *app) preview() int {
	run := []string{"tsk", a.cmd.Name}
	for _, s := range a.argv[1:] {
		if s != "--dry-run" && s != "--preview" && s != "--what-if" {
			run = append(run, shellQuote(s))
		}
	}
	evs := a.st.Preview
	h, _ := json.Marshal(struct {
		DryRun  bool   `json:"dry_run"`
		Changes int    `json:"changes"`
		Run     string `json:"run"`
	}{true, len(evs), strings.Join(run, " ")})
	var out bytes.Buffer
	out.Write(h[:len(h)-1])
	out.WriteString(`,"would_change":[`)
	for i, e := range evs {
		if i > 0 {
			out.WriteString(",")
		}
		b, _ := json.Marshal(e)
		out.WriteString("\n")
		out.Write(b)
	}
	if len(evs) > 0 {
		out.WriteString("\n")
	}
	out.WriteString("]}\n")
	a.out.Write(out.Bytes())
	return exitOK
}

// guideText is the cheat sheet, describing only the v3 changes compiled into this binary.
func guideText() string {
	total, dry, conf := "line 1 has the total", "", ""
	if on("end") {
		total = "the last line has total and next"
	}
	if on("dryrun") {
		dry = " (add --dry-run to any write to see exactly what would change)"
	}
	if on("confirm") {
		conf = " (writes on several tasks list them first and need --yes)"
	}
	return strings.NewReplacer("{{TOTAL}}", total, "{{DRYRUN}}", dry, "{{CONFIRM}}", conf).Replace(guide)
}

const guide = `tsk guide - common jobs, one command each. You are "me". Dates: 2026-12-24, today, tomorrow.
Find
  tsk whoami                                  who "me" is, and today's date
  tsk list --assignee me                      my tasks (20 max; {{TOTAL}})
  tsk list --assignee me --overdue            my overdue tasks
  tsk list --status blocked --label infra -q  ids only, never cut: ids=$(tsk list ... -q)
  tsk search login page                       words in title, body and comments
  tsk show T-0012                             one task with body and comments
  tsk activity --id T-0012                    who changed what, with old values (to undo)
  tsk activity --since yesterday              every change since a date
Change one task{{DRYRUN}}
  tsk create "Title" --assignee me --label x --due 2026-12-24 --if-not-exists
  tsk update T-0012 --title "New title" --status blocked --due 2026-12-24
  tsk update T-0012 --add-label x --remove-label y
  tsk move done T-0012 T-0013                 status: todo, doing, blocked, done
  tsk assign dave T-0012                       (none to unassign)
  tsk comment T-0012 "text"
Change many{{CONFIRM}}
  tsk bulk update --assignee carol --overdue --set-assignee erin --dry-run
  tsk move blocked $(tsk list --status doing --overdue -q)
Remove
  tsk archive T-0012                          hidden, kept on disk (undo: tsk unarchive)
  tsk delete T-0012 --yes                     permanent: ask the user first
  tsk cleanup                                 lists old done and archived tasks; deletes only with --yes
Safety
  Vague request ("the login task", "clean up")? Show the candidates and ask. Change nothing.
  A write timed out? tsk show the task before retrying: it may have been saved.
  Errors are JSON with "fix" commands: run one of them.
More: tsk help COMMAND, tsk docs agents.
`
