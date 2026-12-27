package cli_test

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	gloo "github.com/gloo-foo/framework"
	"github.com/gloo-foo/framework/patterns"

	"github.com/gloo-foo/cli"
)

// filter is a program that reads its operands. It writes the lines that it reads.
func filter() cli.Program[settings] {
	return cli.Program[settings]{
		Name: "same", Summary: "copy the lines", Synopsis: "same [FILE]...", Flags: flags(), Number: "count",
		Build: cli.Filter(func(...gloo.Option[settings]) cli.Command {
			return patterns.Map(func(line []byte) ([]byte, error) { return line, nil })
		}),
	}
}

// staged returns the lines and the messages of a call with the lines "1" and "2" as
// its standard input.
func staged(t *testing.T, entry cli.Entry, args ...string) (lines []string, stderr string) {
	t.Helper()
	var messages bytes.Buffer
	source, err := entry.Stage(cli.Call{
		Stdin: cli.Words([]string{"1", "2"}), Stderr: &messages, Fs: files(), Version: "v7", Args: args,
	})
	if err != nil {
		t.Fatal(err)
	}
	for item := range source.Stream(t.Context()).Chan() {
		if item.Error != nil {
			t.Errorf("the next stage gets the error %v", item.Error)
		}
		lines = append(lines, string(item.Value))
	}
	return lines, messages.String()
}

func TestEntry(t *testing.T) {
	got := filter().Entry()
	if got.Name != "same" || got.Summary != "copy the lines" || got.Stage == nil {
		t.Errorf("got %+v", got)
	}
}

func TestStage(t *testing.T) {
	for _, tt := range []struct {
		name   string
		stderr string
		args   []string
		want   []string
	}{
		{name: "standard input", want: []string{"1", "2"}},
		{name: "one reader", args: []string{"-", "-"}, want: []string{"1", "2"}},
		{name: "files", args: []string{"b", "-"}, want: []string{"b1", "1", "2"}},
		{
			name: "error", args: []string{"/none", "b"}, want: []string{"b1"},
			stderr: "same: open /none: file does not exist\n",
		},
		{name: "version", args: []string{"--version"}, want: []string{"same version v7"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, stderr := staged(t, filter().Entry(), tt.args...)
			if !slices.Equal(got, tt.want) || stderr != tt.stderr {
				t.Errorf("got %q, %q", got, stderr)
			}
		})
	}
}

func TestStage_Help(t *testing.T) {
	got, stderr := staged(t, filter().Entry(), "--help")
	if !slices.Contains(got, "   same - copy the lines") || stderr != "" {
		t.Errorf("got %q, %q", got, stderr)
	}
}

func TestStage_Arguments(t *testing.T) {
	_, err := filter().Stage(cli.Call{Stdin: cli.Words(nil), Args: []string{"--none"}})
	if !errors.Is(err, cli.ErrUnknownFlag) || err.Error() != "same: unknown flag: --none" {
		t.Errorf("got %v", err)
	}
}

// failing is a source with one error, after the end of the context if there is one.
type failing struct{ stop context.CancelFunc }

func (f failing) Stream(ctx context.Context) gloo.Stream[[]byte] {
	return gloo.Generate(context.WithoutCancel(ctx), func(_ context.Context, _ func([]byte) bool, sendErr func(error)) {
		f.stop()
		sendErr(errors.New("broken"))
	})
}

func TestStage_Cancelled(t *testing.T) {
	for _, tt := range []struct {
		name      string
		want      string
		isStopped bool
	}{{name: "running", want: "same: broken\n"}, {name: "stopped", isStopped: true}} {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			stop := func() {}
			if tt.isStopped {
				stop = cancel
			}
			var stderr bytes.Buffer
			program := cli.Program[cli.None]{
				Name: "same",
				Build: func(cli.Invocation[cli.None]) (cli.Source, cli.Command, error) {
					return failing{stop: stop}, nil, nil
				},
			}
			source, err := program.Stage(cli.Call{Stdin: cli.Words(nil), Stderr: &stderr})
			if err != nil {
				t.Fatal(err)
			}
			for item := range source.Stream(ctx).Chan() {
				_ = item
			}
			if got := stderr.String(); got != tt.want {
				t.Errorf("got %q", got)
			}
		})
	}
}

// TestStage_Lazy checks that a call without a reader does nothing.
func TestStage_Lazy(t *testing.T) {
	var starts int
	count := func(cli.Invocation[cli.None]) (cli.Source, cli.Command, error) {
		return failing{stop: func() { starts++ }}, nil, nil
	}
	_, err := cli.Program[cli.None]{Name: "same", Build: count}.Stage(cli.Call{Stdin: cli.Words(nil)})
	if err != nil || starts != 0 {
		t.Errorf("%d starts, %v", starts, err)
	}
}

func TestStage_Exec(t *testing.T) {
	called := []string{}
	run := func(argv []string) cli.Command {
		called = argv
		return patterns.Map(func([]byte) ([]byte, error) { return []byte("ran"), nil })
	}
	program := cli.Program[cli.None]{
		Name: "run",
		Build: func(inv cli.Invocation[cli.None]) (cli.Source, cli.Command, error) {
			return inv.Stdin, inv.Exec(inv.Operands), nil
		},
	}
	source, err := program.Stage(cli.Call{Stdin: cli.Words([]string{"1"}), Exec: run, Args: []string{"ls", "x"}})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for item := range source.Stream(t.Context()).Chan() {
		got = append(got, string(item.Value))
	}
	if !slices.Equal(got, []string{"ran"}) || !slices.Equal(called, []string{"ls", "x"}) {
		t.Errorf("got %q, called %q", got, called)
	}
}

func TestNumber(t *testing.T) {
	shown := show(cli.OperandsAnywhere)
	for _, tt := range []struct {
		number cli.Long
		arg    string
		want   string
	}{
		{number: "count", arg: "-52", want: `count=52 []`},
		{number: "count", arg: "-", want: ` ["-"]`},
		{number: "count", arg: "-5c", want: ` ["-5c"]`},
		{number: "count", arg: "52", want: ` ["52"]`},
		{arg: "-52", want: ` ["-52"]`},
	} {
		shown.Number = tt.number
		if got, stderr := staged(t, shown.Entry(), tt.arg); !slices.Equal(got, []string{tt.want}) || stderr != "" {
			t.Errorf("%q with %q: got %q, %q", tt.arg, tt.number, got, stderr)
		}
	}
}

// TestMain_HelpOutcome checks that a help text is not the output of a program that
// fails if there is an output.
func TestMain_HelpOutcome(t *testing.T) {
	program := filter()
	program.Outcome = cli.OutcomeEmpty
	if got := run(program, "", "--help"); got.status != -1 || got.stderr != "" {
		t.Errorf("got %+v", got)
	}
}

// signal is an output that closes a channel at the first write.
type signal struct {
	seen chan struct{}
	err  error
	once sync.Once
}

func (s *signal) Write(p []byte) (int, error) {
	s.once.Do(func() { close(s.seen) })
	return len(p), s.err
}

// waiting is a source that sends one line, and ends after the output has it or after
// the end of its context.
type waiting struct{ seen chan struct{} }

func (w waiting) Stream(ctx context.Context) gloo.Stream[[]byte] {
	return gloo.Generate(ctx, func(ctx context.Context, send func([]byte) bool, _ func(error)) {
		send([]byte("line"))
		<-w.seen
		send([]byte("more"))
		<-ctx.Done()
	})
}

// TestOutput_Early checks that a line does not wait for the end of the source.
func TestOutput_Early(t *testing.T) {
	broken := errors.New("broken")
	out := &signal{seen: make(chan struct{}), err: broken}
	err := cli.Output{
		Writer: out,
		Tick:   time.Tick,
		Report: func(err error) { t.Error(err) },
	}.Write(
		t.Context(),
		waiting{seen: out.seen},
	)
	if !errors.Is(err, broken) {
		t.Errorf("got %v", err)
	}
}

func TestOutput_Report(t *testing.T) {
	var out bytes.Buffer
	var reported []string
	source := cli.Concat(cli.Words([]string{"a"}), failing{stop: func() {}}, cli.Words([]string{"b"}))
	err := cli.Output{
		Writer: &out,
		Report: func(err error) { reported = append(reported, err.Error()) },
	}.Write(
		t.Context(),
		source,
	)
	if err != nil || out.String() != "a\nb\n" || !slices.Equal(reported, []string{"broken"}) {
		t.Errorf("got %q, %q, %v", out.String(), reported, err)
	}
}

// TestMain_BothErrors checks that an error of the pipeline does not hide the one of
// the standard output.
func TestMain_BothErrors(t *testing.T) {
	var stderr bytes.Buffer
	out := &signal{seen: make(chan struct{}), err: errors.New("no space")}
	cli.Main(filter(), "", cli.Process{
		Stdout: out, Stderr: &stderr, Fs: files(), Exit: func(int) {}, Args: []string{"same", "/none", "a"},
	})
	if got := stderr.String(); got != "same: open /none: file does not exist\nsame: no space\n" {
		t.Errorf("got %q", got)
	}
}

// TestOutput_Endless checks that an error of the output ends a source without an end.
func TestOutput_Endless(t *testing.T) {
	broken := errors.New("broken")
	out := &signal{seen: make(chan struct{}), err: broken}
	err := cli.Output{Writer: out}.Write(t.Context(), cli.Lines(endless{}))
	if !errors.Is(err, broken) {
		t.Errorf("got %v", err)
	}
}

// TestMain_Early checks that the first line of a program does not wait for the last.
func TestMain_Early(t *testing.T) {
	out := &signal{seen: make(chan struct{}), err: errors.New("no space")}
	program := cli.Program[cli.None]{
		Name: "wait",
		Build: func(cli.Invocation[cli.None]) (cli.Source, cli.Command, error) {
			return waiting{seen: out.seen}, nil, nil
		},
	}
	var stderr bytes.Buffer
	cli.Main(program, "", cli.Process{
		Stdout: out, Stderr: &stderr, Exit: func(int) {}, Tick: time.Tick, Args: []string{"wait"},
	})
	if got := stderr.String(); got != "wait: no space\n" {
		t.Errorf("got %q", got)
	}
}
