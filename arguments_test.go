package cli

import (
	"errors"
	"testing"
)

func TestNormal_NoValue(t *testing.T) {
	s := syntaxOf(Program[None]{Flags: []Flag[None]{Parsed[None]("mark", "t", "", nil)}})
	for _, args := range [][]string{{"-t"}, {"f", "--mark"}} {
		if got, err := s.normal(args); !errors.Is(err, ErrNoValue) {
			t.Errorf("%q: got %q, %v", args, got, err)
		}
	}
}

func TestNormal_UnknownFlag(t *testing.T) {
	s := syntaxOf(Program[None]{Flags: []Flag[None]{Switch[None]("all", "a", "")}})
	for _, args := range [][]string{{"-x"}, {"-a1"}, {"--al"}, {"--=x"}} {
		if got, err := s.normal(args); !errors.Is(err, ErrUnknownFlag) {
			t.Errorf("%q: got %q, %v", args, got, err)
		}
	}
}
