package cli

import (
	"slices"
	"strings"
	"unicode/utf8"
)

// syntax is what the reader of the arguments knows about the flags. The value of a
// name is true if the flag has a value.
type syntax struct {
	short map[string]flagName
	long  map[string]bool
	// number is the flag for an argument such as -5, or empty.
	number Long
	// isLast and isOnly are the cases of [Operands].
	isLast bool
	isOnly bool
	// isWordOnly is true if no flag of the program has a letter.
	isWordOnly bool
}

// flagName is the long name of a flag, and whether it has a value.
type flagName struct {
	long     Long
	hasValue bool
}

// syntaxOf returns the syntax of the flags.
func syntaxOf[S any](p Program[S]) syntax {
	s := syntax{
		number:     p.Number,
		short:      map[string]flagName{},
		long:       map[string]bool{"--" + helpFlag: false, "--" + versionFlag: false},
		isWordOnly: true,
	}
	switch p.Operands {
	case OperandsAnywhere:
	case OperandsLast:
		s.isLast = true
	case OperandsOnly:
		s.isOnly = true
	}
	for _, f := range p.Flags {
		s.long["--"+string(f.long)] = !f.isBool
		if f.short != "" {
			s.isWordOnly = false
			s.short[string(f.short)] = flagName{long: f.long, hasValue: !f.isBool}
		}
	}
	return s
}

// normal returns args with the flags first in their long form, then "--", then the
// operands. The flag library does not read each form of a Unix flag, but it reads
// the long one. These are the rules:
//
//   - A1: "--" ends the flags. "-" is an operand.
//   - A2: The value of a long flag is the text after "=", or the next argument.
//   - A3: "-lah" is the flags l, a and h. The value of a letter is the rest of the
//     argument, or the next argument if there is no rest: "-n5" and "-n 5".
//   - A4: An argument that starts with "-" and a digit or a point is an operand, if
//     the digit is not a flag. It is a negative number, as in "seq 5 -1 1".
//   - A5: With OperandsLast the first operand ends the flags.
//   - A6: A flag without its value fails with ErrNoValue.
//   - A7: If no flag of the program has a letter, a long flag can start with one
//     dash, as in "find -type f".
//   - A8: With OperandsOnly each argument is an operand, except "--help" or
//     "--version" as the only one.
//   - A9: A flag that is not known fails with ErrUnknownFlag.
//   - A10: If the program has a Number flag, "-5" sets it to 5.
func (s syntax) normal(args []string) ([]string, error) {
	r := reading{rest: args}
	if s.isOnly {
		isFlag := len(args) == 1 && (args[0] == "--"+helpFlag || args[0] == "--"+versionFlag)
		r.isEnded = !isFlag
	}
	for len(r.rest) > 0 && !r.isEnded {
		next, err := s.next(r)
		if err != nil {
			return nil, err
		}
		r = next
	}
	return slices.Concat(r.flags, []string{"--"}, r.operands, r.rest), nil
}

// reading is the state of the reader of the arguments.
type reading struct {
	flags    []string
	operands []string
	rest     []string
	isEnded  bool
}

// next reads one argument, and the value of it if it is a flag with a value.
func (s syntax) next(r reading) (reading, error) {
	arg := r.rest[0]
	r.rest = r.rest[1:]
	switch {
	case arg == "--":
		r.isEnded = true
	case s.isNumber(Operand(arg)):
		r.flags = append(r.flags, "--"+string(s.number)+"="+arg[1:])
	case !s.isFlag(Operand(arg)):
		r.operands = append(r.operands, arg)
		r.isEnded = s.isLast
	default:
		flags, rest, err := s.flag(Operand(arg), r.rest)
		if err != nil {
			return r, err
		}
		r.flags, r.rest = append(r.flags, flags...), rest
	}
	return r, nil
}

// isNumber reports whether arg is a dash and digits that set the Number flag.
func (s syntax) isNumber(arg Operand) bool {
	digits, hasDash := strings.CutPrefix(string(arg), "-")
	return s.number != "" && hasDash && digits != "" && strings.Trim(digits, "0123456789") == ""
}

// isFlag reports whether arg has the form of a flag.
func (s syntax) isFlag(arg Operand) bool {
	letters, hasDash := strings.CutPrefix(string(arg), "-")
	if !hasDash || letters == "" {
		return false
	}
	_, isKnown := s.short[letters[:1]]
	return isKnown || letters[0] != '.' && (letters[0] < '0' || letters[0] > '9')
}

// flag returns the flags of arg in the long form, and the arguments after them.
func (s syntax) flag(arg Operand, next []string) (flags, rest []string, err error) {
	if strings.HasPrefix(string(arg), "--") {
		return s.longFlag(arg, next)
	}
	if s.isWordOnly {
		return s.longFlag("-"+arg, next)
	}
	return s.letters(string(arg[1:]), next)
}

// longFlag returns the flag with its value.
func (s syntax) longFlag(arg Operand, next []string) (flags, rest []string, err error) {
	name, _, isComplete := strings.Cut(string(arg), "=")
	hasValue, isKnown := s.long[name]
	if !isKnown {
		return nil, nil, ErrUnknownFlag.With(nil, name)
	}
	if !hasValue || isComplete {
		return []string{string(arg)}, next, nil
	}
	if len(next) == 0 {
		return nil, nil, ErrNoValue.With(nil, string(arg))
	}
	return []string{string(arg) + "=" + next[0]}, next[1:], nil
}

// letters returns a flag for each letter, until one of them has a value.
func (s syntax) letters(letters string, next []string) (flags, rest []string, err error) {
	for letters != "" {
		_, size := utf8.DecodeRuneInString(letters)
		letter, after := letters[:size], letters[size:]
		letters = after
		known, isKnown := s.short[letter]
		switch {
		case !isKnown:
			return nil, nil, ErrUnknownFlag.With(nil, "-"+letter)
		case !known.hasValue:
			flags = append(flags, "--"+string(known.long))
		case after != "":
			return append(flags, "--"+string(known.long)+"="+after), next, nil
		default:
			value, others, err := s.longFlag(Operand("--"+string(known.long)), next)
			return append(flags, value...), others, err
		}
	}
	return flags, next, nil
}
