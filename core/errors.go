package core

import (
	"errors"
	"fmt"
)

type Kind string

const (
	KindBadInput     Kind = "bad_input"
	KindNotFound     Kind = "not_found"
	KindConflict     Kind = "conflict"
	KindTimeout      Kind = "timeout"
	KindUnavailable  Kind = "unavailable"
	KindConfirmation Kind = "confirmation_required"
)

// Error is the only error type the core returns. Front-ends render it.
type Error struct {
	Kind       Kind
	Msg        string
	Fix        []string // commands that resolve or investigate the error
	Candidates []Task   // close matches, for "did you mean"
	Existing   *Task    // the conflicting task, for create conflicts
}

func (e *Error) Error() string { return e.Msg }

func Errf(k Kind, format string, a ...any) *Error {
	return &Error{Kind: k, Msg: fmt.Sprintf(format, a...)}
}

func (e *Error) withFix(cmds ...string) *Error {
	e.Fix = append(e.Fix, cmds...)
	return e
}

func AsError(err error) *Error {
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	return &Error{Kind: KindUnavailable, Msg: err.Error()}
}
