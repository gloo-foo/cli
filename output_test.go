package cli

import (
	"errors"
	"io"
	"strings"
	"testing"
)

func TestOutcome_Reported(t *testing.T) {
	program := Program[None]{
		Name:    "x",
		Outcome: OutcomeLines,
		Build: func(inv Invocation[None]) (Source, Command, error) {
			return inv.Input(), nil, nil
		},
	}
	process := Process{Args: []string{"x"}, Stdin: strings.NewReader(""), Stdout: io.Discard}
	if err := program.run("dev", process); !errors.Is(err, errReported) {
		t.Errorf("got %v", err)
	}
}
