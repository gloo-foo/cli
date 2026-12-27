package cli_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	gloo "github.com/gloo-foo/framework"
	"github.com/gloo-foo/framework/patterns"
	"github.com/spf13/afero"

	"github.com/gloo-foo/cli"
)

// settings is the settings type of a command that shows its options.
type settings struct{ seen string }

type (
	all    bool
	human  bool
	one    bool
	count  int
	mark   string
	pair   string
	double int
)

func (v all) Configure(s settings) settings { s.seen += fmt.Sprintf(" all=%t", bool(v)); return s }

func (v human) Configure(s settings) settings { s.seen += fmt.Sprintf(" human=%t", bool(v)); return s }

func (v one) Configure(s settings) settings { s.seen += fmt.Sprintf(" one=%t", bool(v)); return s }

func (v count) Configure(s settings) settings { s.seen += fmt.Sprintf(" count=%d", int(v)); return s }

func (v mark) Configure(s settings) settings { s.seen += fmt.Sprintf(" mark=%q", string(v)); return s }

func (v pair) Configure(s settings) settings { s.seen += fmt.Sprintf(" pair=%q", string(v)); return s }

func (v double) Configure(s settings) settings { s.seen += fmt.Sprintf(" double=%d", int(v)); return s }

func parseDouble(text cli.Value) (gloo.Option[settings], error) {
	n, err := strconv.Atoi(string(text))
	return double(2 * n), err
}

func flags() []cli.Flag[settings] {
	return []cli.Flag[settings]{
		cli.Bool("all", "a", "use all", all(true)),
		cli.Bool("human", "h", "use units", human(true)),
		cli.Bool("column-1", "1", "hide column 1", one(true)),
		cli.Int[count]("count", "n", "stop after NUM"),
		cli.Text[mark]("mark", "t", "use TEXT"),
		cli.List[pair]("pair", "e", "set NAME=VALUE"),
		cli.Parsed("double", "", "use two times NUM", parseDouble),
	}
}

// show is a program that prints its options and its operands.
func show(operands cli.Operands) cli.Program[settings] {
	return cli.Program[settings]{
		Name: "show", Summary: "show the arguments", Synopsis: "show [OPTION]... [WORD]...",
		Flags: flags(), Operands: operands,
		Build: func(inv cli.Invocation[settings]) (cli.Source, cli.Command, error) {
			s := gloo.Configure(settings{}, inv.Options...)
			return cli.Words([]string{fmt.Sprintf("%s %q", strings.TrimSpace(s.seen), inv.Operands)}), nil, nil
		},
	}
}

// result is what a program leaves behind. The status is -1 if it did not call Exit.
type result struct {
	stdout, stderr string
	status         int
}

func files() afero.Fs {
	fs := afero.NewMemMapFs()
	_ = afero.WriteFile(fs, "a", []byte("a1\na2\n"), 0o600)
	_ = afero.WriteFile(fs, "b", []byte("b1\n"), 0o600)
	return fs
}

func run[S any](program cli.Program[S], stdin string, args ...string) result {
	var stdout, stderr bytes.Buffer
	r := result{status: -1}
	cli.Main(program, "1.2.3", cli.Process{
		Stdin: strings.NewReader(stdin), Stdout: &stdout, Stderr: &stderr, Fs: files(),
		Exit: func(status int) { r.status = status },
		Args: slices.Concat([]string{"/bin/x"}, args),
	})
	r.stdout, r.stderr = stdout.String(), stderr.String()
	return r
}

func TestMain_Arguments(t *testing.T) {
	tests := []struct {
		name, want string
		args       []string
		operands   cli.Operands
	}{
		{name: "nothing", want: ` []`},
		{name: "a long flag", args: []string{"--all", "f"}, want: `all=true ["f"]`},
		{name: "a letter", args: []string{"-a", "f"}, want: `all=true ["f"]`},
		{name: "-h is free", args: []string{"-h"}, want: `human=true []`},
		{name: "a flag that is false", args: []string{"--all=false"}, want: ` []`},
		{name: "the order of the program", args: []string{"-n", "1", "-a"}, want: `all=true count=1 []`},
		{name: "a parsed value", args: []string{"--double", "4"}, want: `double=8 []`},
		{name: "a list", args: []string{"-e", "A=1,2", "-eB=3"}, want: `pair="A=1,2" pair="B=3" []`},
		{name: "a number that is 0", args: []string{"-n", "0"}, want: `count=0 []`},
		{name: "a text that is empty", args: []string{"-t", ""}, want: `mark="" []`},
		{name: "A1 end of the flags", args: []string{"-a", "--", "-a", "--"}, want: `all=true ["-a" "--"]`},
		{name: "A1 after an operand", args: []string{"f", "--", "-a"}, want: ` ["f" "-a"]`},
		{name: "A1 a dash", args: []string{"-", "-a"}, want: `all=true ["-"]`},
		{name: "A1 no arguments", args: []string{"--"}, want: ` []`},
		{name: "A2 with =", args: []string{"--mark=a=b"}, want: `mark="a=b" []`},
		{name: "A2 next argument", args: []string{"--mark", "-a", "f"}, want: `mark="-a" ["f"]`},
		{name: "A2 the value is --", args: []string{"--mark", "--", "f"}, want: `mark="--" ["f"]`},
		{name: "A3 letters", args: []string{"-ah1", "f"}, want: `all=true human=true one=true ["f"]`},
		{name: "A3 the rest is the value", args: []string{"-n5", "f"}, want: `count=5 ["f"]`},
		{name: "A3 letters and a value", args: []string{"-an5"}, want: `all=true count=5 []`},
		{name: "A3 letters and the next argument", args: []string{"-an", "5", "f"}, want: `all=true count=5 ["f"]`},
		{name: "A3 a value of 1 character", args: []string{"-t:"}, want: `mark=":" []`},
		{name: "A3 a value that is a dash", args: []string{"-t", "-", "f"}, want: `mark="-" ["f"]`},
		{name: "A3 a value with letters of flags", args: []string{"-tah"}, want: `mark="ah" []`},
		{name: "A3 a negative value", args: []string{"-n", "-1"}, want: `count=-1 []`},
		{name: "A4 negative numbers", args: []string{"5", "-2", "-.5", "-a"}, want: `all=true ["5" "-2" "-.5"]`},
		{name: "A4 a digit that is a flag", args: []string{"-1"}, want: `one=true []`},
		{name: "A4 the first and the last digit", args: []string{"-0", "-9"}, want: ` ["-0" "-9"]`},
		{name: "a word of the flag library", args: []string{"help"}, want: ` ["help"]`},
		{name: "a short word of the flag library", args: []string{"h", "a"}, want: ` ["h" "a"]`},
		{name: "a flag after an operand", args: []string{"f", "-a", "g"}, want: `all=true ["f" "g"]`},
		{
			name: "A5 a command line", args: []string{"-a", "ls", "-a", "--", "-h"}, operands: cli.OperandsLast,
			want: `all=true ["ls" "-a" "--" "-h"]`,
		},
		{
			name: "A5 after --", args: []string{"--", "ls", "-a"}, operands: cli.OperandsLast,
			want: ` ["ls" "-a"]`,
		},
		{
			name:     "A8 no flags",
			args:     []string{"-a", "--", "--help"},
			operands: cli.OperandsOnly,
			want:     ` ["-a" "--" "--help"]`,
		},
		{name: "A8 one argument", args: []string{"-a"}, operands: cli.OperandsOnly, want: ` ["-a"]`},
		{name: "A8 no argument", operands: cli.OperandsOnly, want: ` []`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			want := result{stdout: tt.want + "\n", status: -1}
			if got := run(show(tt.operands), "", tt.args...); got != want {
				t.Errorf("got %+v, want %+v", got, want)
			}
		})
	}
}

func TestMain_RefusedArguments(t *testing.T) {
	tests := []struct {
		name, want string
		args       []string
	}{
		{name: "A9 a long flag", args: []string{"--nope"}, want: "nope"},
		{name: "A9 a letter", args: []string{"-z"}, want: "-z"},
		{name: "A9 a letter after a flag", args: []string{"-az"}, want: "-z"},
		{name: "A9 a letter of 2 bytes", args: []string{"-é"}, want: "-é"},
		{name: "A6 no value", args: []string{"--mark"}, want: "no value for a flag"},
		{name: "A6 no value after an operand", args: []string{"f", "--mark"}, want: "--mark"},
		{name: "A6 no value for a letter", args: []string{"-an"}, want: "--count"},
		{name: "A9 a digit after a letter", args: []string{"-a7"}, want: "-7"},
		{name: "A9 with =", args: []string{"--nope=1"}, want: "--nope"},
		{name: "not a number", args: []string{"-n", "x"}, want: `"x"`},
		{name: "not valid for the program", args: []string{"--double=x"}, want: "--double"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := run(show(cli.OperandsAnywhere), "", tt.args...)
			if got.status != 1 || got.stdout != "" || !strings.HasPrefix(got.stderr, "show: ") ||
				!strings.Contains(got.stderr, tt.want) || strings.Count(got.stderr, "\n") != 1 {
				t.Errorf("got %+v, want 1 line with %q", got, tt.want)
			}
		})
	}
}

func TestMain_Environment(t *testing.T) {
	t.Setenv("YUP_SHOW_COLUMN_1", "true")
	t.Setenv("YUP_SHOW_COUNT", "7")
	if got := run(show(cli.OperandsAnywhere), "", "-n8"); got.stdout != "one=true count=8 []\n" {
		t.Errorf("got %+v", got)
	}
}

func TestMain_Help(t *testing.T) {
	got := run(show(cli.OperandsAnywhere), "", "--help")
	if only := run(show(cli.OperandsOnly), "", "--help"); only != got {
		t.Errorf("got %+v with OperandsOnly", only)
	}
	if got.status != -1 || got.stderr != "" {
		t.Errorf("got %+v", got)
	}
	for _, unwanted := range []string{"VERSION:", "(default"} {
		if strings.Contains(got.stdout, unwanted) {
			t.Errorf("%q in %s", unwanted, got.stdout)
		}
	}
	for _, want := range []string{
		"show - show the arguments", "show [OPTION]... [WORD]...", "--all, -a", "use all", "YUP_SHOW_COLUMN_1", "--help", "--version",
	} {
		if !strings.Contains(got.stdout, want) {
			t.Errorf("no %q in %s", want, got.stdout)
		}
	}
}

func TestMain_Version(t *testing.T) {
	for _, operands := range []cli.Operands{cli.OperandsAnywhere, cli.OperandsOnly} {
		got := run(show(operands), "", "--version")
		if got != (result{stdout: "show version 1.2.3\n", status: -1}) {
			t.Errorf("%d: got %+v", operands, got)
		}
	}
}

// upper is a program that reads its operands or the standard input.
func upper() cli.Program[cli.None] {
	return cli.Program[cli.None]{
		Name: "upper",
		Build: cli.Filter(func(...gloo.Option[cli.None]) cli.Command {
			return patterns.Map(func(line []byte) ([]byte, error) { return bytes.ToUpper(line), nil })
		}),
	}
}

func TestMain_Input(t *testing.T) {
	tests := []struct {
		name, want string
		args       []string
	}{
		{name: "standard input", want: "IN\n"},
		{name: "a file", args: []string{"a"}, want: "A1\nA2\n"},
		{name: "files and a dash", args: []string{"b", "-", "a"}, want: "B1\nIN\nA1\nA2\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := run(upper(), "in\n", tt.args...); got != (result{stdout: tt.want, status: -1}) {
				t.Errorf("got %+v, want %q", got, tt.want)
			}
		})
	}
}

func TestMain_ContinuesAfterAnError(t *testing.T) {
	got := run(upper(), "", "b", "none", "gone", "a")
	lines := strings.Split(got.stderr, "\n")
	if got.status != 1 || got.stdout != "B1\nA1\nA2\n" || len(lines) != 3 ||
		!strings.HasPrefix(
			lines[0],
			"upper: ",
		) || !strings.Contains(lines[0], "none") || !strings.Contains(lines[1], "gone") {
		t.Errorf("got %+v", got)
	}
}

// full is a standard output that takes some bytes and then fails.
type full int

const errFull cli.Error = "no space"

func (f *full) Write(p []byte) (int, error) {
	if *f -= full(len(p)); *f < 0 {
		return 0, errFull
	}
	return len(p), nil
}

func TestMain_OutputFails(t *testing.T) {
	tests := []struct {
		stdin io.Reader
		name  string
	}{
		{name: "at the end", stdin: strings.NewReader("x\n")},
		{name: "before the end", stdin: endless{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stderr bytes.Buffer
			before := runtime.NumGoroutine()
			status := 0
			cli.Main(upper(), "", cli.Process{
				Stdin: tt.stdin, Stdout: new(full), Stderr: &stderr,
				Exit: func(s int) { status = s }, Args: []string{"x"},
			})
			if status != 1 || !strings.Contains(stderr.String(), "no space") {
				t.Errorf("got %d, %q", status, &stderr)
			}
			waitForGoroutines(t, before)
		})
	}
}

const errBuild cli.Error = "fail: no operand"

func TestMain_BuildFails(t *testing.T) {
	program := cli.Program[cli.None]{
		Name:  "fail",
		Build: func(cli.Invocation[cli.None]) (cli.Source, cli.Command, error) { return nil, nil, errBuild },
	}
	if got := run(program, ""); got != (result{stderr: "fail: no operand\n", status: 1}) {
		t.Errorf("got %+v", got)
	}
}

func TestInvocation_InputContinuesAfterAnError(t *testing.T) {
	inv := cli.Invocation[cli.None]{Fs: files(), Operands: []string{"none", "b", "gone", "a"}}
	var lines []string
	failures := 0
	for item := range inv.Input().Stream(t.Context()).Chan() {
		if item.Error != nil {
			failures++
			continue
		}
		lines = append(lines, string(item.Value))
	}
	if failures != 2 || !slices.Equal(lines, []string{"b1", "a1", "a2"}) {
		t.Errorf("got %q and %d errors", lines, failures)
	}
}

// endless is a reader of the line "x" without an end.
type endless struct{}

func (endless) Read(p []byte) (int, error) { return copy(p, "x\n"), nil }

// waitForGoroutines waits until no more goroutines run than before.
func waitForGoroutines(t *testing.T, before int) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); runtime.NumGoroutine() > before; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the pipeline did not stop")
		}
	}
}

// TestMain_OutputFailsFirst has a program that fails without an output line. The
// error of the output is still the error that the user sees.
func TestMain_OutputFailsFirst(t *testing.T) {
	var stderr bytes.Buffer
	program := upper()
	program.Outcome = cli.OutcomeLines
	cli.Main(program, "", cli.Process{
		Stdin: strings.NewReader(strings.Repeat("x", 1<<16) + "\n"), Stdout: new(full), Stderr: &stderr,
		Exit: func(int) {}, Args: []string{"x"},
	})
	if !strings.Contains(stderr.String(), "no space") {
		t.Errorf("got %q", &stderr)
	}
}

// failsOnce is a source with an error between two lines.
type failsOnce struct{ isRead *bool }

func (f failsOnce) Stream(ctx context.Context) gloo.Stream[[]byte] {
	return gloo.Generate(ctx, func(_ context.Context, send func([]byte) bool, sendErr func(error)) {
		*f.isRead = true
		_ = send([]byte("a"))
		sendErr(errFull)
		_ = send([]byte("b"))
	})
}

func TestConcat_ContinuesAfterAnError(t *testing.T) {
	var lines []string
	for item := range cli.Concat(failsOnce{isRead: new(bool)}).Stream(t.Context()).Chan() {
		lines = append(lines, string(item.Value))
	}
	if !slices.Equal(lines, []string{"a", "", "b"}) {
		t.Errorf("got %q", lines)
	}
}

func TestConcat_StopsBeforeTheNextSource(t *testing.T) {
	before := runtime.NumGoroutine()
	isRead := make([]bool, 500)
	for i := range isRead {
		source := cli.Concat(cli.Lines(endless{}), failsOnce{isRead: &isRead[i]})
		got, err := gloo.From(t.Context(), source, patterns.Take[[]byte](2)).Collect()
		if err != nil || len(got) != 2 {
			t.Errorf("got %q, %v", got, err)
		}
	}
	waitForGoroutines(t, before)
	if slices.Contains(isRead, true) {
		t.Error("the next source was read")
	}
}

func TestInvocation_InputStopsWithTheConsumer(t *testing.T) {
	before := runtime.NumGoroutine()
	inv := cli.Invocation[cli.None]{Stdin: cli.Lines(endless{}), Fs: files(), Operands: []string{"-", "none"}}
	got, err := gloo.From(t.Context(), inv.Input(), patterns.Take[[]byte](2)).Collect()
	if err != nil || len(got) != 2 {
		t.Errorf("got %q, %v", got, err)
	}
	waitForGoroutines(t, before)
}

func TestInvocation_InputStopsWithTheContext(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	inv := cli.Invocation[cli.None]{Fs: files(), Operands: []string{"a", "b"}}
	if _, err := inv.Input().Stream(ctx).Collect(); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v", err)
	}
}

func TestThisProcess(t *testing.T) {
	p := cli.ThisProcess()
	if p.Stdin == nil || p.Stdout == nil || p.Stderr == nil || p.Fs == nil || p.Exit == nil || p.Tick == nil ||
		len(p.Args) == 0 {
		t.Errorf("got %+v", p)
	}
}

// FuzzMain checks that each argument list ends in a result or in 1 line of error.
func FuzzMain(f *testing.F) {
	for _, seed := range []string{"-a f", "-n5 --mark x", "-t", "-- -a", "5 -1 1", "-é"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, text string) {
		got := run(show(cli.OperandsAnywhere), "", strings.Split(text, " ")...)
		if (got.status == 1) == (got.stderr == "") {
			t.Errorf("got %+v", got)
		}
	})
}

func TestMain_WordFlags(t *testing.T) {
	program := show(cli.OperandsAnywhere)
	program.Flags = []cli.Flag[settings]{cli.Text[mark]("type", "", ""), cli.Bool("all", "", "", all(true))}
	for _, args := range [][]string{{"d", "-type", "f", "-all"}, {"--all", "-type=f", "d"}} {
		if got := run(program, "", args...); got.stdout != `mark="f" all=true ["d"]`+"\n" {
			t.Errorf("%q: got %+v", args, got)
		}
	}
}

func TestMain_OperandCount(t *testing.T) {
	tests := []struct {
		name string
		want string
		args []string
	}{
		{name: "too few", args: []string{"a"}, want: "show: missing operand\n"},
		{name: "least", args: []string{"a", "b"}},
		{name: "most", args: []string{"a", "b", "c"}},
		{name: "too many", args: []string{"a", "b", "c", "d", "e"}, want: "show: extra operand: d\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			program := show(cli.OperandsAnywhere)
			program.Least, program.Most = 2, 3
			if got := run(program, "", tt.args...); got.stderr != tt.want {
				t.Errorf("got %+v, want %q", got, tt.want)
			}
		})
	}
}

func TestInvocation_Has(t *testing.T) {
	program := cli.Program[cli.None]{
		Name:  "has",
		Flags: []cli.Flag[cli.None]{cli.Switch[cli.None]("yes", "y", ""), cli.Switch[cli.None]("no", "n", "")},
		Build: func(inv cli.Invocation[cli.None]) (cli.Source, cli.Command, error) {
			return cli.Words([]string{fmt.Sprint(inv.Has("yes"), inv.Has("no"))}), nil, nil
		},
	}
	if got := run(program, "", "-y"); got.stdout != "true false\n" {
		t.Errorf("got %+v", got)
	}
}

func TestEach(t *testing.T) {
	first := cli.Program[cli.None]{Name: "first", Build: cli.Each(func(...gloo.Option[cli.None]) cli.Command {
		return patterns.Take[[]byte](1)
	})}
	for want, args := range map[string][]string{"in\n": nil, "a1\nin\nb1\n": {"a", "-", "b"}} {
		if got := run(first, "in\nto\n", args...); got != (result{stdout: want, status: -1}) {
			t.Errorf("%q: got %+v", args, got)
		}
	}
}

func TestMain_Outcome(t *testing.T) {
	tests := []struct {
		name    string
		stdin   string
		outcome cli.Outcome
		status  int
	}{
		{name: "success with lines", stdin: "a", outcome: cli.OutcomeSuccess, status: -1},
		{name: "success without lines", outcome: cli.OutcomeSuccess, status: -1},
		{name: "lines are a failure", stdin: "a", outcome: cli.OutcomeEmpty, status: 1},
		{name: "no lines are not", outcome: cli.OutcomeEmpty, status: -1},
		{name: "lines are not", stdin: "a", outcome: cli.OutcomeLines, status: -1},
		{name: "no lines are a failure", outcome: cli.OutcomeLines, status: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			program := upper()
			program.Outcome = tt.outcome
			if got := run(program, tt.stdin); got.status != tt.status || got.stderr != "" {
				t.Errorf("got %+v, want %d", got, tt.status)
			}
		})
	}
}
