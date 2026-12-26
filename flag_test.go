package cli

import (
	"errors"
	"testing"

	gloo "github.com/gloo-foo/framework"
)

const errValue Error = "not a value"

func TestParsed_Refused(t *testing.T) {
	refuse := func(Value) (gloo.Option[None], error) { return nil, errValue }
	program := Program[None]{Name: "x", Flags: []Flag[None]{Parsed("value", "v", "", refuse)}}
	err := program.run("dev", Process{Args: []string{"x", "-v1"}})
	if !errors.Is(err, ErrFlag) || !errors.Is(err, errValue) {
		t.Errorf("got %v", err)
	}
}

func TestInvocation_OperandErrors(t *testing.T) {
	program := Program[None]{Name: "x", Least: 1, Most: 1}
	if err := program.run("dev", Process{Args: []string{"x"}}); !errors.Is(err, ErrMissingOperand) {
		t.Errorf("got %v", err)
	}
	if err := program.run("dev", Process{Args: []string{"x", "a", "b"}}); !errors.Is(err, ErrExtraOperand) {
		t.Errorf("got %v", err)
	}
}
