package cli

import (
	"slices"

	gloo "github.com/gloo-foo/framework"
	"github.com/spf13/afero"
)

// Command is a part of a pipeline.
type Command = gloo.Command[[]byte, []byte]

// Source is the start of a pipeline.
type Source = gloo.Source[[]byte]

// Name is the name of a program, such as cat.
type Name string

// Summary is the line of the help text that says what a program does.
type Summary string

// Synopsis is the part of the help text that shows how to call a program.
type Synopsis string

// Version is the version of a program. It is an alias, because the linker sets it
// in a variable of type string.
type Version = string

// Operands says which arguments of a program are its flags.
type Operands int

const (
	// OperandsAnywhere lets a flag follow an operand, as in "ls dir -l".
	OperandsAnywhere Operands = iota
	// OperandsLast ends the flags at the first operand. It is for a program whose
	// operands are the command line of another program, as in "xargs ls -l".
	OperandsLast
	// OperandsOnly makes each argument an operand, as in "echo -x". Only "--help" or
	// "--version" as the only argument is a flag.
	OperandsOnly
)

// Program describes a program. S is the settings type of its command package.
type Program[S any] struct {
	Build    Build[S]
	Name     Name
	Summary  Summary
	Synopsis Synopsis
	// Number is the flag that an argument such as -5 sets, as "head -5" does. It is
	// empty if there is none.
	Number   Long
	Flags    []Flag[S]
	Operands Operands
	Outcome  Outcome
	// Least is the number of operands that the program needs.
	Least int
	// Most is the number of operands that the program takes. 0 is no limit.
	Most int
}

// Invocation is one call of a program.
type Invocation[S any] struct {
	// Stdin is the lines of the standard input. The first reader gets them.
	Stdin Source
	Fs    afero.Fs
	// Exec is nil if the program must start a process.
	Exec     Exec
	Options  []gloo.Option[S]
	Operands []string
	switches []Long
}

// Has reports whether the call has the flag that [Switch] made.
func (inv Invocation[S]) Has(long Long) bool { return slices.Contains(inv.switches, long) }

// Build returns the pipeline of an invocation. The command is nil if the source is
// the whole pipeline, as in ls and seq.
type Build[S any] func(Invocation[S]) (Source, Command, error)

// None is the settings type of a program without options.
type None struct{}

// Filter returns the [Build] of a program that reads its operands or the standard
// input, and has no other operands.
func Filter[S any](command func(...gloo.Option[S]) Command) Build[S] {
	return func(inv Invocation[S]) (Source, Command, error) {
		return inv.Input(), command(inv.Options...), nil
	}
}

// Each returns the [Build] of a program that runs its command once for each
// operand, or for the standard input.
func Each[S any](command func(...gloo.Option[S]) Command) Build[S] {
	return func(inv Invocation[S]) (Source, Command, error) {
		inputs := make([]Source, max(1, len(inv.Operands)))
		for i, input := range inv.inputs() {
			inputs[i] = Pipe(input, command(inv.Options...))
		}
		return Concat(inputs...), nil, nil
	}
}
