// Package clitest tests a program of package cli with a table of calls.
package clitest

import (
	"bytes"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/afero"

	"github.com/gloo-foo/cli"
)

// Files is the text of each file, by its path.
type Files map[string]string

// Case is one call of a program and its result.
type Case struct {
	// Written is the files that the call must leave with this text.
	Written Files
	Stdin   string
	Stdout  string
	// Stderr is a part of the standard error. If it is empty, the standard error
	// must be empty.
	Stderr string
	Args   []string
	// Status is the exit status.
	Status int
}

// Check makes each call in a process of its own, with a copy of files.
func Check[S any](t *testing.T, program cli.Program[S], files Files, cases []Case) {
	t.Helper()
	for _, c := range cases {
		t.Run(strings.Join(c.Args, " "), func(t *testing.T) {
			report(t, problems(program, files, c))
		})
	}
}

// problem is a difference between a result and its [Case].
type problem string

// failer is the part of [testing.T] that reports a problem.
type failer interface{ Error(args ...any) }

// report reports each problem.
func report(t failer, found []problem) {
	for _, p := range found {
		t.Error(p)
	}
}

// problems makes the call and returns what differs from c.
func problems[S any](program cli.Program[S], files Files, c Case) []problem {
	fs := afero.NewMemMapFs()
	for path, text := range files {
		_ = afero.WriteFile(fs, path, []byte(text), 0o600)
	}
	var stdout, stderr bytes.Buffer
	status := 0
	cli.Main(program, "test", cli.Process{
		Stdin: strings.NewReader(c.Stdin), Stdout: &stdout, Stderr: &stderr, Fs: fs,
		Exit: func(s int) { status = s },
		Args: slices.Concat([]string{string(program.Name)}, c.Args),
	})
	text := stderr.String()
	isExpected := verdict(strings.Contains(text, c.Stderr) && (c.Stderr != "" || text == ""))
	found := slices.Concat(
		unless(status == c.Status, problem(fmt.Sprintf("status %d, want %d", status, c.Status))),
		unless(stdout.String() == c.Stdout, problem(fmt.Sprintf("output %q, want %q", &stdout, c.Stdout))),
		unless(isExpected, problem(fmt.Sprintf("standard error %q, want %q", text, c.Stderr))),
	)
	for path, want := range c.Written {
		text, err := afero.ReadFile(fs, path)
		isSame := verdict(err == nil && string(text) == want)
		p := problem(fmt.Sprintf("file %s is %q, want %q, %v", path, text, want, err))
		found = append(found, unless(isSame, p)...)
	}
	return found
}

// verdict is true for a good result.
type verdict bool

// unless returns p if the result is not good.
func unless(isGood verdict, p problem) []problem {
	if isGood {
		return nil
	}
	return []problem{p}
}

// CheckMain calls the main function of a program with the argument --version.
func CheckMain(t *testing.T, main func()) {
	t.Helper()
	args := os.Args
	t.Cleanup(func() { os.Args = args })
	os.Args = []string{args[0], "--version"}
	main()
}
