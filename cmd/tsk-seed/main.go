// tsk-seed writes the deterministic benchmark workspace: 140 tasks, an
// activity log, and a frozen clock (Thursday 2026-12-17 10:00 UTC, user alice).
package main

import (
	"flag"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/KakkoiDev/clai/core"
)

var (
	now   = time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	users = []string{"alice", "bob", "carol", "dave", "erin"}
)

type ev = core.Event

func main() {
	out := flag.String("out", "", "directory to create the workspace in")
	flag.Parse()
	if *out == "" {
		fmt.Fprintln(os.Stderr, "usage: tsk-seed -out DIR")
		os.Exit(2)
	}
	root := filepath.Join(*out, core.DirName)
	if err := os.MkdirAll(*out, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	// Seeding is a new-workspace operation. Never replace a user's config,
	// task files or activity log when the destination already exists.
	if err := os.Mkdir(root, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, "cannot create seed workspace:", err)
		os.Exit(1)
	}
	if err := os.MkdirAll(filepath.Join(root, "tasks"), 0o755); err != nil {
		panic(err)
	}
	if err := os.WriteFile(filepath.Join(root, "config"), []byte("user: alice\nclock: "+now.Format(time.RFC3339)+"\n"), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	tasks, evs := build()
	for _, t := range tasks {
		if err := os.WriteFile(filepath.Join(root, "tasks", t.ID+".md"), []byte(core.FormatTask(t)), 0o644); err != nil {
			panic(err)
		}
	}
	sort.SliceStable(evs, func(i, j int) bool { return evs[i].At.Before(evs[j].At) })
	var b strings.Builder
	for _, e := range evs {
		fmt.Fprintf(&b, "%s\t%s\t%s\t%s\t%s\t%s\n", e.At.Format(time.RFC3339), e.ID, e.Actor, e.Field, e.From, e.To)
	}
	if err := os.WriteFile(filepath.Join(root, "activity.log"), []byte(b.String()), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func day(d int, h int) time.Time { return time.Date(2026, 12, d, h, 0, 0, 0, time.UTC) }

type plant struct {
	title, status, assignee, due, body string
	labels                             []string
	archived                           bool
	comments                           []core.Comment
	changes                            []ev // extra events (ID filled in later)
}

func c(d, h int, who, text string) core.Comment {
	return core.Comment{At: day(d, h), Author: who, Text: text}
}
func ch(d, h int, who, field, from, to string) ev {
	return ev{At: day(d, h), Actor: who, Field: field, From: from, To: to}
}

// planted tasks carry the facts the benchmark tasks ask about.
var planted = []plant{
	// Task 3: bob's comment on the export bug.
	{title: "Export drops non-ASCII characters in CSV", status: "doing", assignee: "carol", due: "2026-12-22", labels: []string{"export", "bug"},
		body: "Customers with Japanese names get garbled rows in the CSV export.",
		comments: []core.Comment{c(9, 11, "erin", "Seeing this with customer names too."),
			c(10, 15, "bob", "Root cause: the CSV writer skips the UTF-8 BOM, so Excel opens the file as Shift-JIS. Writing the BOM first fixes it."),
			c(11, 9, "carol", "Picking this up.")}},
	{title: "Export button is hidden on small screens", status: "todo", assignee: "dave", due: "2027-01-08", labels: []string{"export", "ui"},
		comments: []core.Comment{c(12, 10, "erin", "Repro on a 1280px laptop.")}},
	// Task 7: named by a wrong title ("database failover playbook").
	{title: "Write runbook for database failover", status: "doing", assignee: "erin", due: "2026-12-23", labels: []string{"infra", "docs"},
		body: "Steps for promoting the replica when the primary fails."},
	{title: "Test database backup restore", status: "todo", assignee: "bob", due: "2027-01-05", labels: []string{"infra"}},
	// Task 12: unassigned tasks that mention exactly one person.
	{title: "Decide retention period for audit logs", status: "todo", labels: []string{"api"},
		body: "@bob knows the legal requirements here, needs an owner."},
	{title: "Translate the billing emails", status: "todo", labels: []string{"billing"},
		comments: []core.Comment{c(13, 14, "carol", "@dave did the last batch and should take this.")}},
	{title: "Rotate the staging database password", status: "todo", labels: []string{"ops"},
		body: "Last rotated in June. @carol has the vault access."},
	{title: "Profile the slow dashboard query", status: "doing", labels: []string{"api"},
		comments: []core.Comment{c(15, 16, "alice", "@erin wrote this query originally.")}},
	{title: "Clean up unused feature flags", status: "todo", labels: []string{"api"}, body: "Nobody owns this yet."},
	{title: "Collect feedback on the new sidebar", status: "todo", labels: []string{"ui"}},
	// Task 5: overdue doing tasks (due before 2026-12-17) and near misses.
	{title: "Migrate cron jobs to the scheduler", status: "doing", assignee: "bob", due: "2026-12-10", labels: []string{"infra"}},
	{title: "Fix flaky invoice PDF rendering", status: "doing", assignee: "dave", due: "2026-12-12", labels: []string{"billing"}},
	{title: "Update API rate limit docs", status: "doing", assignee: "erin", due: "2026-12-15", labels: []string{"docs", "api"}},
	{title: "Upgrade the CI runners", status: "doing", assignee: "carol", due: "2026-12-16", labels: []string{"infra"}},
	{title: "Add retries to the webhook sender", status: "doing", assignee: "alice", due: "2026-12-11", labels: []string{"api"},
		comments: []core.Comment{c(11, 10, "bob", "Watch out for duplicate deliveries.")}},
	{title: "Ship dark mode toggle", status: "doing", assignee: "dave", due: "2026-12-17", labels: []string{"ui"}},
	{title: "Review the onboarding emails", status: "doing", assignee: "bob", due: "2026-12-20", labels: []string{"docs"}},
	{title: "Write the Q1 hiring plan", status: "todo", assignee: "alice", due: "2026-12-09", labels: []string{"ops"}},
	// H2: alice's overdue tasks, one with comments.
	{title: "Renew the analytics vendor contract", status: "todo", assignee: "alice", due: "2026-12-14", labels: []string{"ops"}},
	// H4: the flaky login test and a decoy.
	{title: "Stabilize the flaky SSO login e2e test", status: "todo", assignee: "carol", due: "2027-01-12", labels: []string{"auth"}},
	{title: "Add rate limiting to the login endpoint", status: "todo", assignee: "bob", due: "2027-01-15", labels: []string{"auth", "api"}},
	// H1: erin's todo billing tasks.
	{title: "Add tax ID field to invoices", status: "todo", assignee: "erin", due: "2027-01-10", labels: []string{"billing"}},
	{title: "Support yen rounding in totals", status: "todo", assignee: "erin", due: "2027-01-14", labels: []string{"billing"}},
	{title: "Send receipts for refunds", status: "todo", assignee: "erin", labels: []string{"billing"}},
	{title: "Reconcile November payouts", status: "done", assignee: "erin", labels: []string{"billing"}},
	// Task 9: archived tasks.
	{title: "Old landing page experiment", status: "done", assignee: "dave", labels: []string{"ui"}, archived: true},
	{title: "Evaluate the 2025 logo options", status: "done", assignee: "bob", labels: []string{"ui"}, archived: true},
	{title: "Q3 offsite planning", status: "done", assignee: "alice", labels: []string{"ops"}, archived: true},
	{title: "Legacy SOAP endpoint shutdown", status: "done", assignee: "carol", labels: []string{"api"}, archived: true},
	{title: "Draft the 2025 security review", status: "blocked", assignee: "erin", labels: []string{"docs"}, archived: true},
	// Task 11 / task 8: recent activity on alice's tasks.
	{title: "Prepare the December release notes", status: "doing", assignee: "alice", due: "2026-12-19", labels: []string{"docs"},
		changes: []ev{ch(14, 9, "alice", "status", "todo", "doing")}},
	{title: "Fix timezone bug in reminders", status: "blocked", assignee: "alice", due: "2026-12-18", labels: []string{"api", "bug"},
		comments: []core.Comment{c(15, 11, "alice", "Blocked until the scheduler migration lands.")},
		changes:  []ev{ch(15, 11, "alice", "status", "doing", "blocked")}},
	{title: "Set up the staging SSO tenant", status: "blocked", assignee: "alice", due: "2026-12-30", labels: []string{"auth", "infra"},
		changes: []ev{ch(8, 10, "alice", "status", "doing", "blocked")}},
	{title: "Draft the API deprecation policy", status: "done", assignee: "alice", labels: []string{"docs", "api"},
		changes: []ev{ch(16, 15, "alice", "status", "doing", "done")}},
	{title: "Add audit events for role changes", status: "todo", assignee: "alice", due: "2027-01-07", labels: []string{"auth"},
		changes: []ev{ch(17, 8, "bob", "assignee", "bob", "alice")}},
	{title: "Benchmark the search index", status: "doing", assignee: "bob", due: "2027-01-06", labels: []string{"infra"},
		changes: []ev{ch(16, 13, "bob", "status", "todo", "doing")}},
	{title: "Remove the v1 upload endpoint", status: "todo", assignee: "dave", due: "2027-01-20", labels: []string{"api"},
		changes: []ev{ch(17, 9, "dave", "due", "2027-01-06", "2027-01-20")}},
}

var verbs = []string{"Refactor", "Document", "Investigate", "Add metrics to", "Write tests for", "Clean up", "Review", "Speed up"}
var objects = []string{"the session store", "the notification queue", "the user import job", "the search API", "the file uploader",
	"the settings page", "the permissions model", "the email templates", "the mobile login flow", "the report builder",
	"the cache layer", "the job scheduler", "the audit trail", "the team invite flow", "the public status page",
	"the Terraform modules", "the Kubernetes manifests", "the load balancer config", "the DNS records", "the log pipeline"}

var infraObjects = map[string]bool{"the cache layer": true, "the job scheduler": true, "the Terraform modules": true,
	"the Kubernetes manifests": true, "the load balancer config": true, "the DNS records": true, "the log pipeline": true}

func build() ([]core.Task, []ev) {
	r := rand.New(rand.NewSource(17))
	var tasks []core.Task
	var evs []ev
	add := func(p plant) {
		id := fmt.Sprintf("T-%04d", len(tasks)+1)
		created := day(1, 9).Add(time.Duration(len(tasks)) * 37 * time.Minute)
		if created.After(day(7, 18)) {
			created = day(7, 18)
		}
		t := core.Task{ID: id, Title: p.title, Status: p.status, Assignee: p.assignee, Labels: p.labels, Due: core.Date(p.due),
			Body: p.body, Archived: p.archived, Comments: p.comments, Created: created, Updated: created}
		if t.Labels == nil {
			t.Labels = []string{}
		}
		sort.Strings(t.Labels)
		if t.Comments == nil {
			t.Comments = []core.Comment{}
		}
		evs = append(evs, ev{At: created, ID: id, Actor: "alice", Field: "created", To: p.title})
		last := created
		for _, cm := range t.Comments {
			evs = append(evs, ev{At: cm.At, ID: id, Actor: cm.Author, Field: "comment", To: cm.Text})
			if cm.At.After(last) {
				last = cm.At
			}
		}
		for _, e := range p.changes {
			e.ID = id
			evs = append(evs, e)
			if e.At.After(last) {
				last = e.At
			}
		}
		if p.archived {
			at := day(5, 12)
			evs = append(evs, ev{At: at, ID: id, Actor: p.assignee, Field: "archived", From: "false", To: "true"})
			if at.After(last) {
				last = at
			}
		}
		t.Updated = last
		tasks = append(tasks, t)
	}
	for _, p := range planted {
		add(p)
	}
	// Filler: generated tasks, no @mentions, never archived, dates before
	// 2026-12-14 so recent-activity questions only see planted changes.
	seen := map[string]bool{}
	for _, p := range planted {
		seen[p.title] = true
	}
	for len(tasks) < 140 {
		obj := objects[r.Intn(len(objects))]
		title := verbs[r.Intn(len(verbs))] + " " + obj
		if seen[title] {
			continue
		}
		seen[title] = true
		labels := []string{}
		if infraObjects[obj] {
			labels = append(labels, "infra")
		}
		extra := []string{"api", "ui", "docs", "mobile", "ops"}[r.Intn(5)]
		if !(extra == "ui" && infraObjects[obj]) {
			labels = append(labels, extra)
		}
		status := []string{"todo", "todo", "doing", "done", "done", "done"}[r.Intn(6)]
		assignee := []string{"bob", "carol", "dave", "erin", "bob", "carol", "dave", "erin", "alice"}[r.Intn(9)]
		if assignee == "alice" && status != "done" {
			status = "done"
		}
		due := ""
		if status != "done" {
			due = day(17, 0).AddDate(0, 0, 3+r.Intn(40)).Format("2006-01-02")
		}
		var changes []ev
		if status != "todo" {
			changes = append(changes, ch(8+r.Intn(5), 10+r.Intn(7), assignee, "status", "todo", status))
		}
		add(plant{title: title, status: status, assignee: assignee, due: due, labels: labels, changes: changes})
	}
	return tasks, evs
}
