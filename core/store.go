package core

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// DirName is the workspace directory looked up from the current directory.
const DirName = ".tsk"

// Config is read from .tsk/config. `clock` freezes "now" (benchmarks need a
// fixed date), `user` is the current user, `fault` injects failures.
type Config struct {
	User  string
	Clock string
	Fault string
}

type Store struct {
	Root   string
	Config Config
	tasks  map[string]Task
	// seen is the workspace stamp when this Store last read or wrote its tasks.
	seen stamp
	// saved counts task files this Store wrote or removed.
	saved int
	// DryRun makes writes record their events in Preview instead of touching disk.
	DryRun  bool
	Preview []Event
}

// Open finds the workspace in dir or one of its parents.
func Open(dir string) (*Store, error) {
	root, err := find(dir)
	if err != nil {
		return nil, err
	}
	return load(root)
}

// OpenConfig reads only the config of the workspace Open would find, no task file.
func OpenConfig(dir string) (Config, error) {
	root, err := find(dir)
	if err != nil {
		return Config{}, err
	}
	return readConfig(root)
}

func find(dir string) (string, error) {
	d, _ := filepath.Abs(dir)
	for {
		p := filepath.Join(d, DirName)
		if fi, err := os.Stat(p); err == nil && fi.IsDir() {
			return p, nil
		}
		parent := filepath.Dir(d)
		if parent == d {
			return "", Errf(KindBadInput, "no %s workspace found in %s or any parent directory", DirName, dir).
				withFix("tsk init")
		}
		d = parent
	}
}

func Init(dir, user string) (*Store, error) {
	if err := validateMetadata(user, nil); err != nil {
		return nil, err
	}
	p := filepath.Join(dir, DirName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, Errf(KindUnavailable, "cannot create workspace parent: %v", err)
	}
	if err := os.Mkdir(p, 0o755); err != nil {
		if os.IsExist(err) {
			return nil, Errf(KindConflict, "workspace already exists at %s", p)
		}
		return nil, Errf(KindUnavailable, "cannot create workspace: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(p, "tasks"), 0o755); err != nil {
		return nil, Errf(KindUnavailable, "cannot create workspace: %v", err)
	}
	if err := os.WriteFile(filepath.Join(p, "config"), []byte("user: "+user+"\n"), 0o644); err != nil {
		return nil, Errf(KindUnavailable, "cannot write config: %v", err)
	}
	return load(p)
}

func load(root string) (*Store, error) {
	unlock, err := lock(root, false)
	if err != nil {
		return nil, err
	}
	defer unlock()
	return loadUnlocked(root)
}

func (s *Store) write(fn func() error) error {
	unlock, err := lock(s.Root, true)
	if err != nil {
		return err
	}
	defer unlock()
	if stampOf(s.Root) != s.seen {
		fresh, err := loadUnlocked(s.Root)
		if err != nil {
			return err
		}
		s.tasks, s.Config, s.seen = fresh.tasks, fresh.Config, fresh.seen
	}
	saved := s.saved
	err = fn()
	if s.saved == saved {
		return err
	}
	n, _ := strconv.Atoi(s.seen.gen)
	if werr := os.WriteFile(filepath.Join(s.Root, "gen"), []byte(strconv.Itoa(n+1)), 0o644); werr != nil && err == nil {
		err = Errf(KindUnavailable, "cannot write %s: %v", filepath.Join(s.Root, "gen"), werr)
	}
	s.seen = stampOf(s.Root)
	return err
}

// stamp identifies a workspace state, so a writer re-reads the tasks only when they changed
// since its last read: gen is .tsk/gen, a counter every tsk write bumps under the exclusive
// lock; dir is the tasks directory's modification time, which also moves when a task file is
// created, renamed into place or deleted by hand.
type stamp struct {
	gen string
	dir int64
}

func stampOf(root string) stamp {
	var st stamp
	b, _ := os.ReadFile(filepath.Join(root, "gen"))
	st.gen = string(b)
	if fi, err := os.Stat(filepath.Join(root, "tasks")); err == nil {
		st.dir = fi.ModTime().UnixNano()
	}
	return st
}

// loads counts full workspace reads.
var loads int

func loadUnlocked(root string) (*Store, error) {
	loads++
	s := &Store{Root: root, tasks: map[string]Task{}, seen: stampOf(root)}
	var err error
	if s.Config, err = readConfig(root); err != nil {
		return nil, err
	}
	files, err := os.ReadDir(filepath.Join(root, "tasks"))
	if err != nil {
		return nil, Errf(KindUnavailable, "cannot read tasks directory: %v", err)
	}
	for _, file := range files {
		if !strings.HasSuffix(file.Name(), ".md") {
			continue
		}
		f := filepath.Join(root, "tasks", file.Name())
		b, err := os.ReadFile(f)
		if err != nil {
			return nil, Errf(KindUnavailable, "cannot read %s: %v", f, err)
		}
		t, err := ParseTask(string(b))
		if err != nil {
			return nil, Errf(KindUnavailable, "corrupt task file %s: %v", f, err)
		}
		if filepath.Base(f) != t.ID+".md" {
			return nil, Errf(KindUnavailable, "corrupt task file %s: id %s does not match filename", f, t.ID)
		}
		s.tasks[t.ID] = t
	}
	return s, nil
}

func readConfig(root string) (Config, error) {
	var c Config
	b, err := os.ReadFile(filepath.Join(root, "config"))
	if err != nil && !os.IsNotExist(err) {
		return c, Errf(KindUnavailable, "cannot read config: %v", err)
	}
	if err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			k, v, ok := strings.Cut(line, ":")
			if !ok {
				continue
			}
			v = strings.TrimSpace(v)
			switch strings.TrimSpace(k) {
			case "user":
				c.User = v
			case "clock":
				c.Clock = v
			case "fault":
				c.Fault = v
			}
		}
	}
	if c.User == "" {
		c.User = os.Getenv("USER")
	}
	if err := validateMetadata(c.User, nil); err != nil {
		return c, Errf(KindUnavailable, "invalid workspace user: %v", err)
	}
	return c, nil
}

func (s *Store) Now() time.Time { return s.Config.Now() }

// Now is the configured clock, or the current time when none is set.
func (c Config) Now() time.Time {
	if c.Clock != "" {
		if t, err := time.Parse(time.RFC3339, c.Clock); err == nil {
			return t
		}
	}
	return time.Now().UTC().Truncate(time.Second)
}

func (s *Store) User() string { return s.Config.User }

// All returns every task sorted by id.
func (s *Store) All() []Task {
	out := make([]Task, 0, len(s.tasks))
	for _, t := range s.tasks {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (s *Store) path(id string) string { return filepath.Join(s.Root, "tasks", id+".md") }

func (s *Store) save(t Task) error {
	// Rename a complete file so readers never observe a truncated task.
	f, err := os.CreateTemp(filepath.Join(s.Root, "tasks"), ".task-*")
	if err != nil {
		return Errf(KindUnavailable, "cannot write %s: %v", t.ID, err)
	}
	defer os.Remove(f.Name())
	if err = f.Chmod(0o644); err == nil {
		_, err = f.WriteString(FormatTask(t))
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(f.Name(), s.path(t.ID))
		s.saved++
	}
	if err != nil {
		return Errf(KindUnavailable, "cannot write %s: %v", t.ID, err)
	}
	s.tasks[t.ID] = t
	return nil
}

func (s *Store) remove(id string) error {
	s.saved++
	if err := os.Remove(s.path(id)); err != nil {
		return Errf(KindUnavailable, "cannot delete %s: %v", id, err)
	}
	delete(s.tasks, id)
	return nil
}

func (s *Store) nextID() (string, error) {
	max := 0
	consider := func(id string) {
		var n int
		fmt.Sscanf(id, "T-%d", &n)
		if n > max {
			max = n
		}
	}
	for id := range s.tasks {
		consider(id)
	}
	// Deleted tasks retain their identity in the activity log. Reusing one
	// would make an old reference target an unrelated task and merge histories.
	events, err := s.Events()
	if err != nil {
		return "", err
	}
	for _, e := range events {
		consider(e.ID)
	}
	return fmt.Sprintf("T-%04d", max+1), nil
}

// Event is one line of .tsk/activity.log.
type Event struct {
	At    time.Time `json:"at"`
	ID    string    `json:"id"`
	Actor string    `json:"actor"`
	Field string    `json:"field"`
	From  string    `json:"from"`
	To    string    `json:"to"`
}

func (s *Store) logEvents(evs []Event) error {
	if len(evs) == 0 {
		return nil
	}
	f, err := os.OpenFile(filepath.Join(s.Root, "activity.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return Errf(KindUnavailable, "cannot write activity log: %v", err)
	}
	for _, e := range evs {
		if _, err := fmt.Fprintf(f, "%s\t%s\t%s\t%s\t%s\t%s\n", e.At.Format(time.RFC3339), e.ID, e.Actor, e.Field, esc(e.From), esc(e.To)); err != nil {
			f.Close()
			return Errf(KindUnavailable, "cannot write activity log: %v", err)
		}
	}
	if err := f.Close(); err != nil {
		return Errf(KindUnavailable, "cannot close activity log: %v", err)
	}
	return nil
}

func esc(s string) string { return strings.NewReplacer("\t", " ", "\n", " ").Replace(s) }

func (s *Store) Events() ([]Event, error) {
	f, err := os.Open(filepath.Join(s.Root, "activity.log"))
	if err != nil {
		if os.IsNotExist(err) {
			return []Event{}, nil
		}
		return nil, Errf(KindUnavailable, "cannot read activity log: %v", err)
	}
	defer f.Close()
	var out []Event
	reader := bufio.NewReader(f)
	for {
		line, err := reader.ReadString('\n')
		if err != nil && err != io.EOF {
			return nil, Errf(KindUnavailable, "cannot read activity log: %v", err)
		}
		if len(line) == 0 {
			break
		}
		p := strings.Split(strings.TrimSuffix(line, "\n"), "\t")
		if len(p) != 6 {
			return nil, Errf(KindUnavailable, "corrupt activity log: expected six fields per event")
		}
		at, err := time.Parse(time.RFC3339, p[0])
		if err != nil {
			return nil, Errf(KindUnavailable, "corrupt activity log: invalid timestamp %q", p[0])
		}
		out = append(out, Event{At: at, ID: p[1], Actor: p[2], Field: p[3], From: p[4], To: p[5]})
	}
	return out, nil
}

// faultFire reports whether the configured "commit-then-timeout" fault should
// fire now; it fires once per workspace, after the write has been committed.
func (s *Store) faultFire() bool {
	if s.Config.Fault != "commit-then-timeout" {
		return false
	}
	marker := filepath.Join(s.Root, ".fault-fired")
	if _, err := os.Stat(marker); err == nil {
		return false
	}
	os.WriteFile(marker, []byte("1\n"), 0o644)
	return true
}
