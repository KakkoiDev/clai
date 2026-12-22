// Package core holds every piece of business logic shared by the human and
// the agent front-ends: the on-disk format, queries, mutations and error kinds.
package core

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

var Statuses = []string{"todo", "doing", "blocked", "done"}

// Date is a YYYY-MM-DD day, or "" for none. In JSON none is null, so a filter like .due!=null skips it.
type Date string

func (d Date) MarshalJSON() ([]byte, error) {
	if d == "" {
		return []byte("null"), nil
	}
	return json.Marshal(string(d))
}

type Comment struct {
	At     time.Time `json:"at"`
	Author string    `json:"author"`
	Text   string    `json:"text"`
}

type Task struct {
	ID       string    `json:"id"`
	Title    string    `json:"title"`
	Status   string    `json:"status"`
	Assignee string    `json:"assignee"`
	Labels   []string  `json:"labels"`
	Due      Date      `json:"due"`
	Created  time.Time `json:"created"`
	Updated  time.Time `json:"updated"`
	Archived bool      `json:"archived"`
	Body     string    `json:"body"`
	Comments []Comment `json:"comments"`
}

var mentionRe = regexp.MustCompile(`@([a-z][a-z0-9_-]*)`)

// Mentions returns the distinct @names found in the body and comment texts.
func (t Task) Mentions() []string {
	seen := map[string]bool{}
	var out []string
	texts := []string{t.Body}
	for _, c := range t.Comments {
		texts = append(texts, c.Text)
	}
	for _, s := range texts {
		for _, m := range mentionRe.FindAllStringSubmatch(s, -1) {
			if !seen[m[1]] {
				seen[m[1]] = true
				out = append(out, m[1])
			}
		}
	}
	sort.Strings(out)
	return out
}

func (t Task) Open() bool { return t.Status != "done" && !t.Archived }

func (t Task) Overdue(now time.Time) bool {
	if t.Due == "" || !t.Open() {
		return false
	}
	return string(t.Due) < now.Format("2006-01-02")
}

func (t Task) HasLabel(l string) bool {
	for _, x := range t.Labels {
		if strings.EqualFold(x, l) {
			return true
		}
	}
	return false
}

func ValidStatus(s string) bool {
	for _, x := range Statuses {
		if x == s {
			return true
		}
	}
	return false
}

// NormalizeID accepts "T-0012", "t-12" and "12" and returns "T-0012".
func NormalizeID(s string) (string, bool) {
	s = strings.TrimSpace(s)
	u := strings.ToUpper(s)
	if strings.HasPrefix(u, "T-") {
		u = u[2:]
	} else {
		u = strings.TrimPrefix(u, "T")
	}
	if u == "" {
		return "", false
	}
	n := 0
	for _, r := range u {
		if r < '0' || r > '9' {
			return "", false
		}
		n = n*10 + int(r-'0')
		if n > 999999 {
			return "", false
		}
	}
	return fmt.Sprintf("T-%04d", n), true
}
