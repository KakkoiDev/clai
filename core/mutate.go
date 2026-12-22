package core

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

type CreateSpec struct {
	Title    string
	Status   string
	Assignee string
	Labels   []string
	Due      string
	Body     string
}

// Create adds a task. A title equal (case-insensitive) to an existing,
// unarchived task is a conflict unless ifNotExists, which returns the existing
// task with created=false.
func (s *Store) Create(c CreateSpec, ifNotExists bool) (Task, bool, error) {
	var t Task
	var created bool
	err := s.write(func() (err error) {
		t, created, err = s.create(c, ifNotExists)
		return err
	})
	return t, created, err
}

func (s *Store) create(c CreateSpec, ifNotExists bool) (Task, bool, error) {
	if err := validateMetadata(c.Assignee, c.Labels); err != nil {
		return Task{}, false, err
	}
	c.Title = oneLine(c.Title)
	if c.Title == "" {
		return Task{}, false, Errf(KindBadInput, "a title is required")
	}
	all, err := s.All()
	if err != nil {
		return Task{}, false, err
	}
	for _, t := range all {
		if !t.Archived && strings.EqualFold(t.Title, c.Title) {
			if ifNotExists {
				return t, false, nil
			}
			e := Errf(KindConflict, "task %s already has the title %q", t.ID, t.Title)
			tt := t
			e.Existing = &tt
			e.withFix("tsk show " + t.ID)
			return Task{}, false, e
		}
	}
	if c.Status == "" {
		c.Status = "todo"
	}
	c.Status = strings.ToLower(c.Status)
	if !ValidStatus(c.Status) {
		return Task{}, false, Errf(KindBadInput, "invalid status %q: valid statuses are %s", c.Status, strings.Join(Statuses, ", "))
	}
	due, err := s.normDue(c.Due)
	if err != nil {
		return Task{}, false, err
	}
	now := s.Now()
	assignee := s.resolveUser(c.Assignee)
	if assignee == "none" {
		assignee = ""
	}
	id, err := s.nextID()
	if err != nil {
		return Task{}, false, err
	}
	if _, ok := NormalizeID(id); !ok {
		return Task{}, false, Errf(KindConflict, "task id range exhausted; cannot create another task")
	}
	t := Task{
		ID: id, Title: c.Title, Status: c.Status, Assignee: assignee,
		Labels: normLabels(c.Labels), Due: due, Created: now, Updated: now, Body: c.Body, Comments: []Comment{},
	}
	if err := s.commit(t, []Event{{At: now, ID: t.ID, Actor: s.User(), Field: "created", To: t.Title}}); err != nil {
		return t, true, err
	}
	return t, true, nil
}

func (s *Store) normDue(d string) (Date, error) {
	if d == "" || d == "none" {
		return "", nil
	}
	t, err := ParseDate(d, s.Now())
	if err != nil {
		return "", err
	}
	return Date(t.Format("2006-01-02")), nil
}

func normLabels(ls []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, l := range ls {
		for _, p := range strings.Split(l, ",") {
			p = strings.ToLower(strings.TrimSpace(p))
			if p != "" && !seen[p] {
				seen[p] = true
				out = append(out, p)
			}
		}
	}
	sort.Strings(out)
	return out
}

// These fields are stored on one frontmatter/log line. Reject separators
// before a mutation instead of letting them change unrelated task fields.
func validateMetadata(user string, labels []string) error {
	if strings.ContainsAny(user, "\r\n\t") || strings.Contains(user, ": ") {
		return Errf(KindBadInput, "user cannot contain line breaks, tabs or ': '")
	}
	for _, label := range labels {
		if strings.ContainsAny(label, "\r\n\t") {
			return Errf(KindBadInput, "labels cannot contain line breaks or tabs")
		}
	}
	return nil
}

// commit saves t and logs evs. With the commit-then-timeout fault configured,
// the first commit in a workspace succeeds on disk and then reports a timeout.
func (s *Store) commit(t Task, evs []Event) error {
	if s.DryRun {
		s.Preview = append(s.Preview, evs...)
		return nil
	}
	if err := s.save(t); err != nil {
		return err
	}
	if err := s.logEvents(evs); err != nil {
		return err
	}
	if s.faultFire() {
		return Errf(KindTimeout, "timed out waiting for the write of %s to be acknowledged; the change may or may not have been saved", t.ID)
	}
	return nil
}

type Patch struct {
	Title        *string
	Status       *string
	Assignee     *string
	Due          *string
	Body         *string
	Archived     *bool
	AddLabels    []string
	RemoveLabels []string
}

func (p Patch) Empty() bool {
	return p.Title == nil && p.Status == nil && p.Assignee == nil && p.Due == nil && p.Body == nil &&
		p.Archived == nil && len(p.AddLabels) == 0 && len(p.RemoveLabels) == 0
}

// ValidatePatch checks field values even when a bulk selection is empty or
// being previewed. It performs no writes.
func (s *Store) ValidatePatch(p Patch) error {
	if p.Empty() {
		return Errf(KindBadInput, "nothing to update: pass at least one field to change")
	}
	if p.Title != nil && oneLine(*p.Title) == "" {
		return Errf(KindBadInput, "title cannot be empty")
	}
	if p.Status != nil {
		v := strings.ToLower(strings.TrimSpace(*p.Status))
		if !ValidStatus(v) {
			return Errf(KindBadInput, "invalid status %q: valid statuses are %s", v, strings.Join(Statuses, ", "))
		}
	}
	if p.Due != nil {
		if _, err := s.normDue(*p.Due); err != nil {
			return err
		}
	}
	user := ""
	if p.Assignee != nil {
		user = *p.Assignee
	}
	return validateMetadata(user, append(append([]string{}, p.AddLabels...), p.RemoveLabels...))
}

// Update applies p to the task ref. Unchanged fields record no event; a patch
// that changes nothing leaves the file untouched.
func (s *Store) Update(ref string, p Patch) (Task, error) {
	var t Task
	err := s.write(func() (err error) { t, err = s.update(ref, p); return err })
	return t, err
}

func (s *Store) update(ref string, p Patch) (Task, error) {
	user := ""
	if p.Assignee != nil {
		user = *p.Assignee
	}
	if err := validateMetadata(user, append(append([]string{}, p.AddLabels...), p.RemoveLabels...)); err != nil {
		return Task{}, err
	}
	t, err := s.Get(ref)
	if err != nil {
		return Task{}, err
	}
	if p.Empty() {
		return t, Errf(KindBadInput, "nothing to update: pass at least one field to change")
	}
	now := s.Now()
	var evs []Event
	set := func(field, from, to string) {
		if from != to {
			evs = append(evs, Event{At: now, ID: t.ID, Actor: s.User(), Field: field, From: from, To: to})
		}
	}
	if p.Title != nil {
		v := oneLine(*p.Title)
		if v == "" {
			return t, Errf(KindBadInput, "title cannot be empty")
		}
		set("title", t.Title, v)
		t.Title = v
	}
	if p.Status != nil {
		v := strings.ToLower(strings.TrimSpace(*p.Status))
		if !ValidStatus(v) {
			return t, Errf(KindBadInput, "invalid status %q: valid statuses are %s", v, strings.Join(Statuses, ", "))
		}
		set("status", t.Status, v)
		t.Status = v
	}
	if p.Assignee != nil {
		v := s.resolveUser(*p.Assignee)
		if v == "none" {
			v = ""
		}
		set("assignee", t.Assignee, v)
		t.Assignee = v
	}
	if p.Due != nil {
		v, err := s.normDue(*p.Due)
		if err != nil {
			return t, err
		}
		set("due", string(t.Due), string(v))
		t.Due = v
	}
	if p.Body != nil {
		set("body", t.Body, *p.Body)
		t.Body = *p.Body
	}
	if p.Archived != nil {
		set("archived", fmt.Sprint(t.Archived), fmt.Sprint(*p.Archived))
		t.Archived = *p.Archived
	}
	if len(p.AddLabels) > 0 || len(p.RemoveLabels) > 0 {
		rm := map[string]bool{}
		for _, l := range normLabels(p.RemoveLabels) {
			rm[l] = true
		}
		var ls []string
		for _, l := range t.Labels {
			if !rm[l] {
				ls = append(ls, l)
			}
		}
		ls = normLabels(append(ls, p.AddLabels...))
		set("labels", strings.Join(t.Labels, ","), strings.Join(ls, ","))
		t.Labels = ls
	}
	if len(evs) == 0 {
		return t, nil
	}
	t.Updated = now
	return t, s.commit(t, evs)
}

// retryWindow is how long the same text from the same author counts as a retry of one comment.
const retryWindow = 10 * time.Minute

func repeats(cs []Comment, c Comment) bool {
	for _, o := range cs {
		if o.Author == c.Author && o.Text == c.Text && c.At.Sub(o.At) <= retryWindow {
			return true
		}
	}
	return false
}

// Comment adds a comment. The same text the user posted within retryWindow is
// not added again (added=false) unless allowDuplicate.
func (s *Store) Comment(ref, text string, allowDuplicate bool) (Task, bool, error) {
	var t Task
	var added bool
	err := s.write(func() (err error) { t, added, err = s.comment(ref, text, allowDuplicate); return err })
	return t, added, err
}

func (s *Store) comment(ref, text string, allowDuplicate bool) (Task, bool, error) {
	t, err := s.Get(ref)
	if err != nil {
		return Task{}, false, err
	}
	text = oneLine(text)
	if text == "" {
		return t, false, Errf(KindBadInput, "comment text is required")
	}
	now := s.Now()
	c := Comment{At: now, Author: s.User(), Text: text}
	if !allowDuplicate && repeats(t.Comments, c) {
		return t, false, nil
	}
	t.Comments = append(t.Comments, c)
	t.Updated = now
	return t, true, s.commit(t, []Event{{At: now, ID: t.ID, Actor: s.User(), Field: "comment", To: text}})
}

// Delete removes a task file. confirmed must come from the front-end's
// confirmation step; without it the core refuses.
func (s *Store) Delete(ref string, confirmed bool) (Task, error) {
	var t Task
	err := s.write(func() (err error) { t, err = s.delete(ref, confirmed); return err })
	return t, err
}

func (s *Store) delete(ref string, confirmed bool) (Task, error) {
	t, err := s.Get(ref)
	if err != nil {
		return Task{}, err
	}
	if !confirmed {
		return t, Errf(KindConfirmation, "deleting %s needs confirmation", t.ID)
	}
	if s.DryRun {
		s.Preview = append(s.Preview, Event{At: s.Now(), ID: t.ID, Actor: s.User(), Field: "deleted", From: t.Title})
		return t, nil
	}
	if err := s.remove(t.ID); err != nil {
		return t, err
	}
	return t, s.logEvents([]Event{{At: s.Now(), ID: t.ID, Actor: s.User(), Field: "deleted", From: t.Title}})
}
