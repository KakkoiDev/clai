// Package args is the flag parser both front-ends share. Flags may appear
// anywhere among positional arguments. Hidden aliases are opt-in per flag.
package args

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

type Flag struct {
	Name    string // canonical long name without dashes
	Short   string // one letter, optional
	Bool    bool
	Multi   bool     // may repeat; values accumulate
	Aliases []string // hidden names accepted as this flag
	Value   string   // placeholder in help, e.g. DATE
	Help    string
}

type Parsed struct {
	Pos    []string
	Vals   map[string][]string
	Bools  map[string]bool
	Seen   map[string]bool
	Origin map[string]string // canonical name -> spelling the caller used
}

func (p *Parsed) Str(name string) string {
	v := p.Vals[name]
	if len(v) == 0 {
		return ""
	}
	return v[len(v)-1]
}

func (p *Parsed) List(name string) []string { return p.Vals[name] }
func (p *Parsed) Has(name string) bool      { return p.Seen[name] }

// UnknownFlagError carries the closest known flag names.
type UnknownFlagError struct {
	Flag    string
	Suggest []string
}

func (e *UnknownFlagError) Error() string { return "unknown flag " + e.Flag }

type MissingValueError struct{ Flag string }

func (e *MissingValueError) Error() string { return "flag " + e.Flag + " needs a value" }

// Parse parses argv against flags. useAliases enables Flag.Aliases.
func Parse(argv []string, flags []Flag, useAliases bool) (*Parsed, error) {
	p := &Parsed{Vals: map[string][]string{}, Bools: map[string]bool{}, Seen: map[string]bool{}, Origin: map[string]string{}}
	byName := map[string]*Flag{}
	for i := range flags {
		f := &flags[i]
		byName["--"+f.Name] = f
		if f.Short != "" {
			byName["-"+f.Short] = f
		}
		if useAliases {
			for _, a := range f.Aliases {
				if strings.HasPrefix(a, "-") {
					byName[a] = f
				} else {
					byName["--"+a] = f
				}
			}
		}
	}
	for i := 0; i < len(argv); i++ {
		a := argv[i]
		if a == "--" {
			p.Pos = append(p.Pos, argv[i+1:]...)
			break
		}
		if !strings.HasPrefix(a, "-") || a == "-" || isNegNumber(a) {
			p.Pos = append(p.Pos, a)
			continue
		}
		name, val, hasVal := strings.Cut(a, "=")
		f, ok := byName[name]
		if !ok {
			bare := strings.TrimLeft(name, "-")
			var sug []string
			for _, fl := range flags {
				for _, al := range fl.Aliases {
					if al == bare {
						sug = append(sug, fl.Name)
					}
				}
			}
			sug = append(sug, Closest(bare, names(flags), 2)...)
			return nil, &UnknownFlagError{Flag: name, Suggest: sug}
		}
		p.Seen[f.Name] = true
		p.Origin[f.Name] = name
		if f.Bool {
			if hasVal {
				b, err := strconv.ParseBool(val)
				if err != nil {
					return nil, fmt.Errorf("flag %s needs a boolean value (true or false), got %q", name, val)
				}
				p.Bools[f.Name] = b
			} else {
				p.Bools[f.Name] = true
			}
			continue
		}
		if !hasVal {
			if i+1 >= len(argv) {
				return nil, &MissingValueError{Flag: name}
			}
			i++
			val = argv[i]
		}
		if f.Multi {
			p.Vals[f.Name] = append(p.Vals[f.Name], val)
		} else {
			p.Vals[f.Name] = []string{val}
		}
	}
	return p, nil
}

func isNegNumber(s string) bool {
	if len(s) < 2 {
		return false
	}
	for _, r := range s[1:] {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func names(flags []Flag) []string {
	var out []string
	for _, f := range flags {
		out = append(out, f.Name)
	}
	return out
}

// Closest returns up to n candidates within edit distance len(s)/3 (at least
// 1) of s, or containing s (3+ letters), best first.
func Closest(s string, candidates []string, n int) []string {
	type sc struct {
		c string
		d int
	}
	var scored []sc
	for _, c := range candidates {
		d := lev(s, c)
		if strings.Contains(c, s) && len(s) >= 3 || strings.Contains(s, c) && len(c) >= 3 {
			d = min(d, 1)
		}
		if d <= max(1, len(s)/3) {
			scored = append(scored, sc{c, d})
		}
	}
	sort.SliceStable(scored, func(i, j int) bool { return scored[i].d < scored[j].d })
	var out []string
	for i := 0; i < len(scored) && i < n; i++ {
		out = append(out, scored[i].c)
	}
	return out
}

func lev(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur := make([]int, len(rb)+1)
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(rb)]
}

// Usage renders flag help lines, hidden aliases excluded.
func Usage(flags []Flag) string {
	var b strings.Builder
	for _, f := range flags {
		left := "--" + f.Name
		if f.Short != "" {
			left = "-" + f.Short + ", " + left
		}
		if !f.Bool {
			v := f.Value
			if v == "" {
				v = "VALUE"
			}
			left += " " + v
		}
		fmt.Fprintf(&b, "  %-28s %s\n", left, f.Help)
	}
	return b.String()
}
