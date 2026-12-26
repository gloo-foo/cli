package cli

import (
	"bufio"
	"io"

	gloo "github.com/gloo-foo/framework"
)

// Outcome says whether the output of a program without an error is a failure. It
// is then the exit status 1 without a message.
type Outcome int

const (
	// OutcomeSuccess is for a program whose output does not matter.
	OutcomeSuccess Outcome = iota
	// OutcomeEmpty is for a program that fails if there is an output, as diff.
	OutcomeEmpty
	// OutcomeLines is for a program that fails if there is no output, as grep.
	OutcomeLines
)

// lineCount is a number of lines.
type lineCount int

// isFailure reports whether this number of output lines is a failure.
func (o Outcome) isFailure(count lineCount) bool {
	return o == OutcomeEmpty && count > 0 || o == OutcomeLines && count == 0
}

// errReported is the result of a failure that needs no message.
const errReported Error = "the pipeline failed"

// write writes the lines to w and counts them. It passes each error of the stream
// to report. It ends at the first error of w.
func write(lines gloo.Stream[[]byte], w io.Writer, report func(error)) (lineCount, error) {
	out := bufio.NewWriter(w)
	var result error
	count := lineCount(0)
	for item := range lines.Chan() {
		if item.Error != nil {
			report(item.Error)
			result = errReported
			continue
		}
		if err := gloo.OutputWithTerminator(out, gloo.NewLine, item.Value); err != nil {
			lines.Discard()
			return count, err
		}
		count++
	}
	if err := out.Flush(); err != nil {
		return count, err
	}
	return count, result
}
