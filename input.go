package cli

import (
	"context"
	"io"

	gloo "github.com/gloo-foo/framework"
)

// stdinOperand is the operand that stands for the standard input.
const stdinOperand = "-"

// Input returns the files that the operands name, or the standard input if there
// is no operand. The operand "-" is the standard input too.
func (inv Invocation[S]) Input() Source { return Concat(inv.inputs()...) }

// inputs returns the source of each operand, or the standard input.
func (inv Invocation[S]) inputs() []Source {
	if len(inv.Operands) == 0 {
		return []Source{inv.File(stdinOperand)}
	}
	files := make([]Source, len(inv.Operands))
	for i, operand := range inv.Operands {
		files[i] = inv.File(Operand(operand))
	}
	return files
}

// Path is the path of a file, for a command that opens it.
type Path = gloo.File

// Operand is an argument that is not a flag and not the value of one.
type Operand string

// File returns the file that operand names. The operand "-" is the standard input.
func (inv Invocation[S]) File(operand Operand) Source {
	if operand == stdinOperand {
		return Lines(inv.Stdin)
	}
	return gloo.ByteFileSource(inv.Fs, []gloo.File{gloo.File(operand)})
}

// Lines returns the lines of r.
func Lines(r io.Reader) Source { return gloo.ByteReaderSource([]io.Reader{r}) }

// Words returns one line for each word.
func Words(words []string) Source {
	lines := make([][]byte, len(words))
	for i, word := range words {
		lines[i] = []byte(word)
	}
	return gloo.SliceSource(lines)
}

// Pipe returns the output of command for source, as a source.
func Pipe(source Source, command Command) Source { return piped{source: source, command: command} }

type piped struct {
	source  Source
	command Command
}

func (p piped) Stream(ctx context.Context) gloo.Stream[[]byte] {
	return p.command.Execute(ctx, p.source.Stream(ctx))
}

// Concat returns the sources one after the other. An error of a source does not
// end it.
func Concat(sources ...Source) Source { return concatenation(sources) }

type concatenation []Source

func (c concatenation) Stream(ctx context.Context) gloo.Stream[[]byte] {
	return gloo.Generate(ctx, func(ctx context.Context, send func([]byte) bool, sendErr func(error)) {
		for _, source := range c {
			forward(source.Stream(ctx), send, sendErr)
			if ctx.Err() != nil {
				return
			}
		}
	})
}

// forward sends the items of in. The context of in ends in when the consumer stops.
func forward(in gloo.Stream[[]byte], send func([]byte) bool, sendErr func(error)) {
	for item := range in.Chan() {
		if item.Error != nil {
			sendErr(item.Error)
			continue
		}
		send(item.Value)
	}
}
