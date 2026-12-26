package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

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
	// Args is the name of the program and its arguments.
	Args []string
}

// ThisProcess returns the process that runs.
func ThisProcess() Process {
	return Process{
		Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr,
		Fs: afero.NewOsFs(), Exit: os.Exit, Args: os.Args,
	}
}

// Main runs a program. These are the rules:
//
//   - M1: The output of the pipeline goes to the standard output.
//   - M2: Main writes each error to the standard error, after the name of the
//     program. At the end it calls Exit with the status 1. Without an error, Main
//     returns, but [Outcome] can make the output a failure.
//   - M3: An error of the pipeline does not end the program. "cat a none b" writes
//     a and b. An error of the standard output ends it.
//   - M4: --help writes the help text, and --version the version. Neither has a
//     letter, so "-h" and "-v" are free for the program.
//   - M5: The rules A1 to A9 say how Main reads the arguments.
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

// report writes err after the name of the program. The errors of some commands
// start with the name.
func (p Program[S]) report(w io.Writer, err error) {
	prefix := string(p.Name) + ": "
	_, _ = fmt.Fprintf(w, "%s%s\n", prefix, strings.TrimPrefix(err.Error(), prefix))
}

// run reads the arguments and runs the pipeline.
func (p Program[S]) run(version Version, process Process) error {
	command := &urf.Command{
		Name:                      string(p.Name),
		Usage:                     string(p.Summary),
		UsageText:                 string(p.Synopsis),
		Version:                   version,
		HideHelp:                  true,
		HideVersion:               true,
		DisableSliceFlagSeparator: true,
		Writer:                    process.Stdout,
		ErrWriter:                 process.Stderr,
		ExitErrHandler:            func(context.Context, *urf.Command, error) {},
		OnUsageError:              func(_ context.Context, _ *urf.Command, err error, _ bool) error { return err },
		Flags:                     p.urfave(),
		Action: func(ctx context.Context, c *urf.Command) error {
			return p.action(ctx, c, process)
		},
	}
	args, err := syntaxOf(p.Flags, p.Operands).normal(process.Args[1:])
	if err != nil {
		return err
	}
	return command.Run(context.Background(), slices.Concat([]string{string(p.Name)}, args))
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

// action runs the pipeline of a call.
func (p Program[S]) action(ctx context.Context, c *urf.Command, process Process) error {
	if c.Bool(versionFlag) {
		urf.ShowVersion(c)
		return nil
	}
	inv, err := p.invocation(c, process)
	if err != nil {
		return err
	}
	source, command, err := p.Build(inv)
	if err != nil {
		return err
	}
	lines := source.Stream(ctx)
	if command != nil {
		lines = command.Execute(ctx, lines)
	}
	count, err := write(lines, process.Stdout, func(err error) { p.report(process.Stderr, err) })
	if err == nil && p.Outcome.isFailure(count) {
		return errReported
	}
	return err
}

// invocation returns the call that the arguments make.
func (p Program[S]) invocation(c *urf.Command, process Process) (Invocation[S], error) {
	inv := Invocation[S]{Stdin: process.Stdin, Fs: process.Fs, Operands: c.Args().Slice()}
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
