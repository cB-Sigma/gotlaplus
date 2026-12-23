// Package errors is gotlaplus's stand-in for the standard errors package,
// written in the Go it can translate.
package errors

type errorString struct{ s string }

func (e *errorString) Error() string { return e.s }

// New returns an error that is equal only to itself.
func New(text string) error { return &errorString{text} }

// Wrapped is the error fmt.Errorf builds.
type Wrapped struct {
	Msg string
	Err error // the %w operand, or nil
}

func (e *Wrapped) Error() string { return e.Msg }
func (e *Wrapped) Unwrap() error { return e.Err }

func Unwrap(err error) error {
	u, ok := err.(interface{ Unwrap() error })
	if !ok {
		return nil
	}
	return u.Unwrap()
}

// Is reports whether err, or an error it wraps, is target.
func Is(err, target error) bool {
	for err != nil {
		if err == target {
			return true
		}
		err = Unwrap(err)
	}
	return false
}

// As is translated where it is called, because it depends on the type of
// target.
func As(err error, target any) bool { panic("gotlaplus: intrinsic") }

func Join(errs ...error) error { panic("gotlaplus: not supported") }
