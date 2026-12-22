package core

import (
	"fmt"
	"strconv"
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
	// A byte count distinguishes literal Markdown headings from stored comments
	// and preserves meaningful whitespace in descriptions. Legacy files have
	// no count and continue to use the original heading-based parser.
	fmt.Fprintf(&b, "body-bytes: %d\n", len(t.Body))
	b.WriteString("---\n")
	if t.Body != "" {
		b.WriteString(t.Body)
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
	bodyBytes := -1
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
			t.Due = Date(v)
		case "created":
			at, err := time.Parse(time.RFC3339, v)
			if err != nil {
				return t, fmt.Errorf("invalid created timestamp %q", v)
			}
			t.Created = at
		case "updated":
			at, err := time.Parse(time.RFC3339, v)
			if err != nil {
				return t, fmt.Errorf("invalid updated timestamp %q", v)
			}
			t.Updated = at
		case "archived":
			if v != "true" && v != "false" {
				return t, fmt.Errorf("invalid archived value %q", v)
			}
			t.Archived = v == "true"
		case "body-bytes":
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 {
				return t, fmt.Errorf("invalid body byte count %q", v)
			}
			bodyBytes = n
		}
	}
	if id, ok := NormalizeID(t.ID); !ok || id != t.ID {
		return t, fmt.Errorf("invalid or missing id %q", t.ID)
	}
	if t.Title == "" {
		return t, fmt.Errorf("missing title")
	}
	if !ValidStatus(t.Status) {
		return t, fmt.Errorf("invalid status %q", t.Status)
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
	if bodyBytes >= 0 {
		if bodyBytes > len(body) {
			return t, fmt.Errorf("body byte count exceeds file length")
		}
		t.Body = body[:bodyBytes]
		suffix := body[bodyBytes:]
		if bodyBytes > 0 {
			if !strings.HasPrefix(suffix, "\n") {
				return t, fmt.Errorf("missing body terminator")
			}
			suffix = suffix[1:]
		}
		comments, has = strings.CutPrefix(suffix, "\n## Comments\n")
		if !has && suffix != "" {
			return t, fmt.Errorf("unexpected content after body")
		}
	}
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
