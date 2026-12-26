package clitest

import (
	"os"
	"strings"
	"testing"

	"github.com/spf13/afero"

	"github.com/gloo-foo/cli"
)

// save is a program that writes its operands to the file "out" and its input to
// the standard output.
func save() cli.Program[cli.None] {
	return cli.Program[cli.None]{
		Name: "save",
		Build: func(inv cli.Invocation[cli.None]) (cli.Source, cli.Command, error) {
			err := afero.WriteFile(inv.Fs, "out", []byte(strings.Join(inv.Operands, " ")), 0o600)
			return cli.Concat(cli.Lines(inv.Stdin), inv.File("in")), nil, err
		},
	}
}

func TestCheck(t *testing.T) {
	Check(t, save(), Files{"in": "b\n"}, []Case{
		{Args: []string{"x", "y"}, Stdin: "a\n", Stdout: "a\nb\n", Written: Files{"out": "x y", "in": "b\n"}},
		{Args: []string{"--nope"}, Stderr: "unknown flag", Status: 1},
	})
}

func TestProblems(t *testing.T) {
	good := Case{Stdin: "a\n", Stdout: "a\n", Stderr: "in", Status: 1}
	tests := []struct {
		change func(Case) Case
		name   string
		want   string
	}{
		{name: "status", change: func(c Case) Case { c.Status = 0; return c }, want: "status 1, want 0"},
		{name: "output", change: func(c Case) Case { c.Stdout = "b"; return c }, want: `output "a\n", want "b"`},
		{name: "other error", change: func(c Case) Case { c.Stderr = "zz"; return c }, want: "standard error"},
		{name: "no error", change: func(c Case) Case { c.Stderr = ""; return c }, want: "standard error"},
		{name: "file", change: func(c Case) Case { c.Written = Files{"out": "x"}; return c }, want: `file out is ""`},
		{name: "no file", change: func(c Case) Case { c.Written = Files{"gone": ""}; return c }, want: "file gone"},
	}
	if got := problems(save(), nil, good); len(got) != 0 {
		t.Errorf("got %q", got)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := problems(save(), nil, tt.change(good)); len(got) != 1 ||
				!strings.Contains(string(got[0]), tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCheckMain(t *testing.T) {
	var got []string
	t.Run("call", func(t *testing.T) { CheckMain(t, func() { got = os.Args[1:] }) })
	if len(got) != 1 || got[0] != "--version" || len(os.Args) > 1 && os.Args[1] == "--version" {
		t.Errorf("got %q, then %q", got, os.Args)
	}
}

// failures counts the reports.
type failures int

func (f *failures) Error(...any) { *f++ }

func TestReport(t *testing.T) {
	var got failures
	if report(&got, []problem{"a", "b"}); got != 2 {
		t.Errorf("got %d", got)
	}
}
