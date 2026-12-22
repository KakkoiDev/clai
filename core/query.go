package core

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type Filter struct {
	Status        []string
	Assignee      string // "" any, "none" unassigned, "me" current user
	Label         string
	Text          string // case-insensitive substring of title, body or comments
	Overdue       bool
	DueBefore     string
	ModifiedAfter *time.Time
	Archived      string // "" or "exclude" (default), "include", "only"
	Mentions      string
}

func (s *Store) resolveUser(u string) string {
	u = strings.TrimPrefix(strings.TrimSpace(u), "@")
	if u == "me" {
		return s.User()
	}
	return u
}

func (s *Store) validateFilter(f *Filter) error {
	var want []string
	for _, st := range f.Status {
		st = strings.ToLower(strings.TrimSpace(st))
		if st == "open" {
			want = append(want, "todo", "doing", "blocked")
			continue
		}
		if !ValidStatus(st) {
			return Errf(KindBadInput, "invalid status %q: valid statuses are %s, or open for all but done", st, strings.Join(Statuses, ", "))
		}
		want = append(want, st)
	}
	f.Status = want
	switch f.Archived {
	case "", "exclude", "include", "only":
	default:
		return Errf(KindBadInput, "invalid archived mode %q: use exclude, include or only", f.Archived)
	}
	if f.DueBefore != "" {
		d, err := ParseDate(f.DueBefore, s.Now())
		if err != nil {
			return err
		}
		f.DueBefore = d.Format("2006-01-02")
	}
	return nil
}

// Query returns the tasks matching f, sorted by id.
func (s *Store) Query(f Filter) ([]Task, error) {
	if err := s.validateFilter(&f); err != nil {
		return nil, err
	}
	now := s.Now()
	assignee := s.resolveUser(f.Assignee)
	mentions := s.resolveUser(f.Mentions)
	text := strings.ToLower(f.Text)
	var changed map[string]bool
	if f.ModifiedAfter != nil {
		changed = map[string]bool{}
		events, err := s.Events()
		if err != nil {
			return nil, err
		}
		for _, e := range events {
			if !e.At.Before(*f.ModifiedAfter) {
				changed[e.ID] = true
			}
		}
	}
	all, err := s.All()
	if err != nil {
		return nil, err
	}
	out := []Task{}
	for _, t := range all {
		switch f.Archived {
		case "", "exclude":
			if t.Archived {
				continue
			}
		case "only":
			if !t.Archived {
				continue
			}
		}
		if len(f.Status) > 0 && !contains(f.Status, t.Status) {
			continue
		}
		if assignee == "none" && t.Assignee != "" {
			continue
		}
		if assignee != "" && assignee != "none" && !strings.EqualFold(t.Assignee, assignee) {
			continue
		}
		if f.Label != "" && !t.HasLabel(f.Label) {
			continue
		}
		if f.Overdue && !t.Overdue(now) {
			continue
		}
		if f.DueBefore != "" && (t.Due == "" || string(t.Due) >= f.DueBefore) {
			continue
		}
		if changed != nil && !changed[t.ID] {
			continue
		}
		if mentions != "" && !contains(t.Mentions(), mentions) {
			continue
		}
		if text != "" && len(MatchFields(t, text)) == 0 {
			continue
		}
		out = append(out, t)
	}
	return out, nil
}

// MatchFields lists where text occurs in t: "title", "body", "comment:N".
func MatchFields(t Task, text string) []string {
	text = strings.ToLower(text)
	var where []string
	if strings.Contains(strings.ToLower(t.Title), text) {
		where = append(where, "title")
	}
	if strings.Contains(strings.ToLower(t.Body), text) {
		where = append(where, "body")
	}
	for i, c := range t.Comments {
		if strings.Contains(strings.ToLower(c.Text), text) {
			where = append(where, "comment:"+strconv.Itoa(i+1))
		}
	}
	return where
}

// SearchHit is one search result: the task and the words that matched.
type SearchHit struct {
	Task    Task
	Score   int
	Matched []string
}

// Search ranks open and archived tasks by how many query words they contain.
// A task matches when it contains at least one word of three letters or more.
func (s *Store) Search(q string) ([]SearchHit, error) {
	all, err := s.All()
	if err != nil {
		return nil, err
	}
	words := searchWords(q)
	var hits []SearchHit
	for _, t := range all {
		hay := strings.ToLower(t.Title + "\n" + t.Body)
		for _, c := range t.Comments {
			hay += "\n" + strings.ToLower(c.Author+" "+c.Text)
		}
		title := strings.ToLower(t.Title)
		score := 0
		var matched []string
		for _, w := range words {
			if strings.Contains(hay, w) {
				score++
				if strings.Contains(title, w) {
					score++
				}
				matched = append(matched, w)
			}
		}
		if score > 0 {
			hits = append(hits, SearchHit{Task: t, Score: score, Matched: matched})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].Score > hits[j].Score })
	return hits, nil
}

var stop = map[string]bool{"the": true, "and": true, "for": true, "with": true, "task": true, "about": true, "that": true, "this": true}

func searchWords(q string) []string {
	var out []string
	for _, w := range strings.FieldsFunc(strings.ToLower(q), func(r rune) bool {
		return !(unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) || r == '@' || r == '-')
	}) {
		w = strings.TrimPrefix(w, "@")
		if utf8.RuneCountInString(w) >= 3 && !stop[w] {
			out = append(out, w)
		}
	}
	return out
}

// Get resolves an id. A non-id argument is matched against titles: an exact
// case-insensitive title match resolves; anything else is not_found with the
// closest titles as candidates.
func (s *Store) Get(ref string) (Task, error) {
	if id, ok := NormalizeID(ref); ok {
		t, ok, err := s.task(id)
		if err != nil {
			return Task{}, err
		}
		if ok {
			return t, nil
		}
		return Task{}, Errf(KindNotFound, "no task with id %s", id).withFix("tsk list")
	}
	all, err := s.All()
	if err != nil {
		return Task{}, err
	}
	for _, t := range all {
		if strings.EqualFold(t.Title, strings.TrimSpace(ref)) {
			return t, nil
		}
	}
	e := Errf(KindNotFound, "no task with id or title %q", ref)
	hits, err := s.Search(ref)
	if err != nil {
		return Task{}, err
	}
	for i, h := range hits {
		if i == 3 {
			break
		}
		e.Candidates = append(e.Candidates, h.Task)
	}
	e.withFix(fmt.Sprintf("tsk search %q", ref))
	return Task{}, e
}

func contains(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

var weekdays = map[string]time.Weekday{"sunday": 0, "monday": 1, "tuesday": 2, "wednesday": 3, "thursday": 4, "friday": 5, "saturday": 6}

// ParseDate accepts YYYY-MM-DD, RFC3339, today, yesterday, tomorrow, weekday
// names (the most recent one, today included), and Nd / Nw (days/weeks ago).
func ParseDate(s string, now time.Time) (time.Time, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	switch v {
	case "today":
		return day, nil
	case "yesterday":
		return day.AddDate(0, 0, -1), nil
	case "tomorrow":
		return day.AddDate(0, 0, 1), nil
	}
	v = strings.TrimPrefix(v, "last ")
	if wd, ok := weekdays[v]; ok {
		back := (int(day.Weekday()) - int(wd) + 7) % 7
		return day.AddDate(0, 0, -back), nil
	}
	for _, unit := range []struct {
		suf  string
		days int
	}{{"d", 1}, {"w", 7}} {
		if n, err := strconv.Atoi(strings.TrimSuffix(v, unit.suf)); err == nil && strings.HasSuffix(v, unit.suf) && n >= 0 {
			return day.AddDate(0, 0, -n*unit.days), nil
		}
	}
	if t, err := time.Parse("2006-01-02", v); err == nil {
		return t, nil
	}
	if t, err := time.Parse(time.RFC3339, strings.ToUpper(v)); err == nil {
		return t, nil
	}
	return time.Time{}, Errf(KindBadInput, "invalid date %q: use YYYY-MM-DD, today, yesterday, a weekday name, or Nd (days ago)", s)
}

// Activity returns change events, oldest first, filtered by time, the task's
// current assignee, and task id.
func (s *Store) Activity(since *time.Time, assignee, id string) ([]Event, error) {
	assignee = s.resolveUser(assignee)
	if id != "" {
		n, ok := NormalizeID(id)
		if !ok {
			return nil, Errf(KindBadInput, "invalid task id %q", id)
		}
		id = n
	}
	if assignee != "" {
		if err := s.all(); err != nil {
			return nil, err
		}
	}
	out := []Event{}
	events, err := s.Events()
	if err != nil {
		return nil, err
	}
	for _, e := range events {
		if since != nil && e.At.Before(*since) {
			continue
		}
		if id != "" && e.ID != id {
			continue
		}
		if assignee != "" {
			t, ok := s.tasks[e.ID]
			want := assignee
			if want == "none" {
				want = ""
			}
			if !ok || !strings.EqualFold(t.Assignee, want) {
				continue
			}
		}
		out = append(out, e)
	}
	return out, nil
}

// Resolve maps "me" to the current user and strips a leading @.
func (s *Store) Resolve(u string) string { return s.resolveUser(u) }

// ByActor keeps the events made by actor ("me" for the current user); an empty actor keeps all.
func (s *Store) ByActor(evs []Event, actor string) []Event {
	if actor == "" {
		return evs
	}
	actor = s.resolveUser(actor)
	out := []Event{}
	for _, e := range evs {
		if strings.EqualFold(e.Actor, actor) {
			out = append(out, e)
		}
	}
	return out
}
