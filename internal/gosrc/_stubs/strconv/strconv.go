// Package strconv is gotlaplus's stand-in for the standard strconv package.
package strconv

import "errors"

// ErrSyntax is what the parsing functions return for text that is not a
// number or a boolean. The standard library wraps it in a *NumError.
var ErrSyntax = errors.New("invalid syntax")

func Itoa(i int) string { panic("gotlaplus: intrinsic") }

func Atoi(s string) (int, error) {
	neg := false
	if len(s) > 0 && (s[0] == '-' || s[0] == '+') {
		neg = s[0] == '-'
		s = s[1:]
	}
	if len(s) == 0 {
		return 0, ErrSyntax
	}
	n := 0
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, ErrSyntax
		}
		n = n*10 + int(s[i]-'0')
	}
	if neg {
		n = -n
	}
	return n, nil
}

func FormatBool(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

func ParseBool(s string) (bool, error) {
	switch s {
	case "1", "t", "T", "true", "TRUE", "True":
		return true, nil
	case "0", "f", "F", "false", "FALSE", "False":
		return false, nil
	}
	return false, ErrSyntax
}

func Quote(s string) string { return "\"" + s + "\"" }
