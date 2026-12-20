package core

import (
	"fmt"
	"strings"
	"time"
)

// FormatTask renders a task as Markdown with a frontmatter block.
func FormatTask(t Task) string {
	var b strings.Builder
	b.WriteString("---\n")
	fmt.Fprintf(&b, "id: %s\n", t.ID)
	fmt.Fprintf(&b, "title: %s\n", oneLine(t.Title))
	fmt.Fprintf(&b, "status: %s\n", t.Status)
	fmt.Fprintf(&b, "assignee: %s\n", t.Assignee)
	fmt.Fprintf(&b, "labels: [%s]\n", strings.Join(t.Labels, ", "))
	fmt.Fprintf(&b, "due: %s\n", t.Due)
	fmt.Fprintf(&b, "created: %s\n", t.Created.UTC().Format(time.RFC3339))
	fmt.Fprintf(&b, "updated: %s\n", t.Updated.UTC().Format(time.RFC3339))
	fmt.Fprintf(&b, "archived: %t\n", t.Archived)
	b.WriteString("---\n")
	body := strings.TrimRight(t.Body, "\n")
	if body != "" {
		b.WriteString(body)
		b.WriteString("\n")
	}
	if len(t.Comments) > 0 {
		b.WriteString("\n## Comments\n")
		for _, c := range t.Comments {
			fmt.Fprintf(&b, "- %s @%s: %s\n", c.At.UTC().Format(time.RFC3339), c.Author, oneLine(c.Text))
		}
	}
	return b.String()
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// ParseTask is the inverse of FormatTask.
func ParseTask(s string) (Task, error) {
	var t Task
	if !strings.HasPrefix(s, "---\n") {
		return t, fmt.Errorf("missing frontmatter")
	}
	rest := s[4:]
	fm, body, ok := strings.Cut(rest, "\n---\n")
	if !ok {
		return t, fmt.Errorf("unterminated frontmatter")
	}
	for _, line := range strings.Split(fm, "\n") {
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		switch strings.TrimSpace(k) {
		case "id":
			t.ID = v
		case "title":
			t.Title = v
		case "status":
			t.Status = v
		case "assignee":
			t.Assignee = v
		case "labels":
			v = strings.TrimSuffix(strings.TrimPrefix(v, "["), "]")
			t.Labels = []string{}
			for _, l := range strings.Split(v, ",") {
				if l = strings.TrimSpace(l); l != "" {
					t.Labels = append(t.Labels, l)
				}
			}
		case "due":
			t.Due = v
		case "created":
			t.Created, _ = time.Parse(time.RFC3339, v)
		case "updated":
			t.Updated, _ = time.Parse(time.RFC3339, v)
		case "archived":
			t.Archived = v == "true"
		}
	}
	if t.ID == "" {
		return t, fmt.Errorf("missing id")
	}
	if t.Labels == nil {
		t.Labels = []string{}
	}
	t.Comments = []Comment{}
	desc, comments, has := strings.Cut(body, "\n## Comments\n")
	if !has && strings.HasPrefix(body, "## Comments\n") {
		desc, comments, has = "", strings.TrimPrefix(body, "## Comments\n"), true
	}
	t.Body = strings.TrimSpace(desc)
	if has {
		for _, line := range strings.Split(comments, "\n") {
			line = strings.TrimPrefix(line, "- ")
			ts, rest, ok := strings.Cut(line, " @")
			if !ok {
				continue
			}
			at, err := time.Parse(time.RFC3339, ts)
			if err != nil {
				continue
			}
			author, text, _ := strings.Cut(rest, ": ")
			t.Comments = append(t.Comments, Comment{At: at, Author: author, Text: text})
		}
	}
	return t, nil
}
