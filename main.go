package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	gloo "github.com/gloo-foo/framework"
	"github.com/spf13/afero"
	urf "github.com/urfave/cli/v3"
)

// Error is the type of the errors of this package.
type Error = gloo.Error

const (
	// ErrFlag reports a flag whose value is not valid.
	ErrFlag Error = "invalid value of a flag"
	// ErrMissingOperand reports a call with too few operands.
	ErrMissingOperand Error = "missing operand"
	// ErrExtraOperand reports the first operand that is too much.
	ErrExtraOperand Error = "extra operand"
	// ErrUnknownFlag reports a flag that the program does not have.
	ErrUnknownFlag Error = "unknown flag"
	// ErrNoValue reports a flag that needs a value and has none.
	ErrNoValue Error = "no value for a flag"
)

// exitFailure is the exit status of a program that fails.
const exitFailure = 1

const (
	helpFlag    = "help"
	versionFlag = "version"
)

// Process is what a program uses of its process.
type Process struct {
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
	Fs     afero.Fs
	// Exit ends the process with a status.
	Exit func(int)
	// Tick is [time.Tick]. [Output] has the rule.
	Tick func(time.Duration) <-chan time.Time
	// Args is the name of the program and its arguments.
	Args []string
}

// ThisProcess returns the process that runs.
func ThisProcess() Process {
	return Process{
		Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr,
		Fs: afero.NewOsFs(), Exit: os.Exit, Tick: time.Tick, Args: os.Args,
	}
}

// Main runs a program. These are the rules:
//
//   - M1: The output of the pipeline goes to the standard output. [Output] says when.
//   - M2: Main writes each error to the standard error, after the name of the
//     program. At the end it calls Exit with the status 1. Without an error, Main
//     returns, but [Outcome] can make the output a failure.
//   - M3: An error of the pipeline does not end the program. "cat a none b" writes
//     a and b. An error of the standard output ends it.
//   - M4: --help writes the help text, and --version the version. Neither has a
//     letter, so "-h" and "-v" are free for the program.
//   - M5: The rules A1 to A10 say how Main reads the arguments.
func Main[S any](program Program[S], version Version, process Process) {
	err := program.run(version, process)
	if err == nil {
		return
	}
	if !errors.Is(err, errReported) {
		program.report(process.Stderr, err)
	}
	process.Exit(exitFailure)
}

// run writes the output of the call that the process makes.
func (p Program[S]) run(version Version, process Process) error {
	result, err := p.output(Call{
		Stdin: Lines(process.Stdin), Stderr: process.Stderr, Fs: process.Fs,
		Version: version, Args: process.Args[1:],
	})
	if err != nil {
		return err
	}
	written := Output{
		Writer: process.Stdout, Tick: process.Tick,
		Report: func(err error) { p.report(process.Stderr, err) },
	}.print(context.Background(), result.source)
	if written.err == nil && (written.hasErrors || result.outcome.isFailure(written)) {
		return errReported
	}
	return written.err
}

// named is an error after the name of the program.
type named struct {
	err  error
	name Name
}

// Error returns the message. The errors of some commands start with the name.
func (n named) Error() string {
	prefix := string(n.name) + ": "
	return prefix + strings.TrimPrefix(n.err.Error(), prefix)
}

// Unwrap returns the error without the name.
func (n named) Unwrap() error { return n.err }

// report writes err after the name of the program.
func (p Program[S]) report(w io.Writer, err error) {
	_, _ = fmt.Fprintln(w, named{name: p.Name, err: err})
}

// callOutput is what a call writes, and what an output means.
type callOutput struct {
	source  Source
	outcome Outcome
}

// output reads the arguments and returns the output of the call.
func (p Program[S]) output(call Call) (callOutput, error) {
	args, err := syntaxOf(p).normal(call.Args)
	if err != nil {
		return callOutput{}, err
	}
	text := &bytes.Buffer{}
	result := callOutput{source: Lines(text)}
	command := &urf.Command{
		Name:                      string(p.Name),
		Usage:                     string(p.Summary),
		UsageText:                 string(p.Synopsis),
		Version:                   call.Version,
		HideHelp:                  true,
		HideVersion:               true,
		DisableSliceFlagSeparator: true,
		Writer:                    text,
		ErrWriter:                 text,
		ExitErrHandler:            func(context.Context, *urf.Command, error) {},
		OnUsageError:              func(_ context.Context, _ *urf.Command, err error, _ bool) error { return err },
		Flags:                     p.urfave(),
		Action: func(_ context.Context, c *urf.Command) error {
			if c.Bool(versionFlag) {
				urf.ShowVersion(c)
				return nil
			}
			source, buildErr := p.pipeline(c, call)
			result = callOutput{source: source, outcome: p.Outcome}
			return buildErr
		},
	}
	err = command.Run(context.Background(), slices.Concat([]string{string(p.Name)}, args))
	return result, err
}

// pipeline returns the pipeline of a call.
func (p Program[S]) pipeline(c *urf.Command, call Call) (Source, error) {
	inv, err := p.invocation(c, call)
	if err != nil {
		return nil, err
	}
	source, command, err := p.Build(inv)
	if err != nil || command == nil {
		return source, err
	}
	return Pipe(source, command), nil
}

// urfave returns the flags of the program, and those that each program has.
func (p Program[S]) urfave() []urf.Flag {
	flags := make([]urf.Flag, 0, len(p.Flags)+2)
	for _, f := range p.Flags {
		flags = append(flags, f.declare(describe(p.Name, f.long, f.short, f.usage)))
	}
	return append(flags,
		declareBool(describe(p.Name, helpFlag, "", "show this help")),
		declareBool(describe(p.Name, versionFlag, "", "show the version")),
	)
}

// invocation returns the call that the arguments make.
func (p Program[S]) invocation(c *urf.Command, call Call) (Invocation[S], error) {
	inv := Invocation[S]{Stdin: readOnce(call.Stdin), Fs: call.Fs, Exec: call.Exec, Operands: c.Args().Slice()}
	if len(inv.Operands) < p.Least {
		return inv, ErrMissingOperand
	}
	if p.Most > 0 && len(inv.Operands) > p.Most {
		return inv, ErrExtraOperand.With(nil, inv.Operands[p.Most])
	}
	for _, f := range p.Flags {
		if c.Bool(string(f.long)) {
			inv.switches = append(inv.switches, f.long)
		}
	}
	options, err := p.options(c)
	inv.Options = options
	return inv, err
}

// options returns the options that the flags select.
func (p Program[S]) options(c *urf.Command) ([]gloo.Option[S], error) {
	var options []gloo.Option[S]
	for _, f := range p.Flags {
		selected, err := f.options(c, f.long)
		if err != nil {
			return nil, err
		}
		options = append(options, selected...)
	}
	return options, nil
}
