// Package render holds the text renderers both front-ends can use.
package render

import (
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/KakkoiDev/clai/core"
	"golang.org/x/term"
)

func IsTTY(f *os.File) bool { return term.IsTerminal(int(f.Fd())) }

// CheckedWriter records output failures even when a renderer cannot return
// them directly. Front-ends use it to avoid reporting a successful export
// when its destination is full or closed.
type CheckedWriter struct {
	io.Writer
	Err error
}

func (w *CheckedWriter) Write(p []byte) (int, error) {
	n, err := w.Writer.Write(p)
	if err == nil && n < len(p) {
		err = io.ErrShortWrite
	}
	if w.Err == nil {
		w.Err = err
	}
	return n, err
}

func Table(w io.Writer, ts []core.Task, now time.Time) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tSTATUS\tASSIGNEE\tDUE\tLABELS\tTITLE")
	for _, t := range ts {
		due := t.Due
		if t.Overdue(now) {
			due += "!"
		}
		a := t.Assignee
		if a == "" {
			a = "-"
		}
		if due == "" {
			due = "-"
		}
		title := t.Title
		if t.Archived {
			title += " (archived)"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", t.ID, t.Status, a, due, strings.Join(t.Labels, ","), title)
	}
	tw.Flush()
}

func Detail(w io.Writer, t core.Task, now time.Time) {
	fmt.Fprintf(w, "%s  %s\n", t.ID, t.Title)
	a := t.Assignee
	if a == "" {
		a = "(unassigned)"
	}
	due := t.Due
	if due == "" {
		due = "(none)"
	} else if t.Overdue(now) {
		due += " (overdue)"
	}
	fmt.Fprintf(w, "Status:   %s\n", t.Status)
	fmt.Fprintf(w, "Assignee: %s\n", a)
	fmt.Fprintf(w, "Labels:   %s\n", strings.Join(t.Labels, ", "))
	fmt.Fprintf(w, "Due:      %s\n", due)
	fmt.Fprintf(w, "Created:  %s   Updated: %s\n", t.Created.Format("2006-01-02 15:04"), t.Updated.Format("2006-01-02 15:04"))
	if t.Archived {
		fmt.Fprintln(w, "Archived: yes")
	}
	if t.Body != "" {
		fmt.Fprintf(w, "\n%s\n", t.Body)
	}
	if len(t.Comments) > 0 {
		fmt.Fprintf(w, "\nComments (%d)\n", len(t.Comments))
		for _, c := range t.Comments {
			fmt.Fprintf(w, "  %s @%s: %s\n", c.At.Format("2006-01-02 15:04"), c.Author, c.Text)
		}
	}
}

func Events(w io.Writer, evs []core.Event) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "WHEN\tTASK\tBY\tCHANGE")
	for _, e := range evs {
		var ch string
		switch e.Field {
		case "created":
			ch = fmt.Sprintf("created %q", e.To)
		case "deleted":
			ch = fmt.Sprintf("deleted %q", e.From)
		case "comment":
			ch = fmt.Sprintf("commented: %s", e.To)
		default:
			ch = fmt.Sprintf("%s: %s -> %s", e.Field, blank(e.From), blank(e.To))
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", e.At.Format("2006-01-02 15:04"), e.ID, e.Actor, ch)
	}
	tw.Flush()
}

func blank(s string) string {
	if s == "" {
		return "(none)"
	}
	return s
}
