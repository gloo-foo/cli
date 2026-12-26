package cli

import (
	"context"
	"io"
	"sync/atomic"

	gloo "github.com/gloo-foo/framework"
	"github.com/spf13/afero"
)

// Exec returns the command that argv calls: the name of a program and its
// arguments. It lets a program such as xargs run the programs of a shell.
type Exec func(argv []string) Command

// Call is one call of a program as a stage of a pipeline.
type Call struct {
	// Stdin is the output of the stage before this one.
	Stdin Source
	// Stderr is for the errors. The stages of a pipeline run at the same time, so a
	// Stderr that they share must be safe for that.
	Stderr io.Writer
	Fs     afero.Fs
	// Exec can be nil. The program then starts a process.
	Exec    Exec
	Version Version
	// Args is the arguments, without the name of the program.
	Args []string
}

// Entry is a program in a table of programs. It hides the settings type, so that
// one table can hold each program.
type Entry struct {
	// Stage returns the output of a call. [Program.Stage] has the rules.
	Stage   func(Call) (Source, error)
	Name    Name
	Summary Summary
}

// Entry returns the entry of the program.
func (p Program[S]) Entry() Entry { return Entry{Name: p.Name, Summary: p.Summary, Stage: p.Stage} }

// Stage returns the output of a call. These are the rules:
//
//   - S1: Stage reads the arguments as [Main] does. An argument that is not valid is
//     an error of Stage, after the name of the program.
//   - S2: The program runs when the stream of the output starts, not before.
//   - S3: An error of the pipeline goes to Stderr, after the name of the program. It
//     does not go to the next stage, and it does not end this one.
//   - S4: After the end of the context, there are no more messages.
//   - S5: The output for --help is the help text, and for --version the version.
//   - S6: The program reads Stdin one time. A second read gives no lines, as in
//     "cat - -".
func (p Program[S]) Stage(call Call) (Source, error) {
	output, err := p.output(call)
	if err != nil {
		return nil, named{name: p.Name, err: err}
	}
	return stage{source: output.source, report: func(err error) { p.report(call.Stderr, err) }}, nil
}

// stage is a source whose errors go to report.
type stage struct {
	source Source
	report func(error)
}

func (s stage) Stream(ctx context.Context) gloo.Stream[[]byte] {
	return gloo.Generate(ctx, func(ctx context.Context, send func([]byte) bool, _ func(error)) {
		forward(s.source.Stream(ctx), send, func(err error) {
			if ctx.Err() == nil {
				s.report(err)
			}
		})
	})
}

// once is a source that gives its lines to the first reader only.
type once struct {
	source  Source
	isTaken *atomic.Bool
}

// readOnce returns the source for one reader.
func readOnce(source Source) Source { return once{source: source, isTaken: &atomic.Bool{}} }

func (o once) Stream(ctx context.Context) gloo.Stream[[]byte] {
	if o.isTaken.Swap(true) {
		return gloo.SliceSource[[]byte](nil).Stream(ctx)
	}
	return o.source.Stream(ctx)
}
