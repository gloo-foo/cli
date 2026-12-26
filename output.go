package cli

import (
	"bufio"
	"context"
	"io"
	"time"

	"github.com/destel/rill"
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

// isFailure reports whether the output that p wrote is a failure.
func (o Outcome) isFailure(p printer) bool {
	return o == OutcomeEmpty && p.hasLines || o == OutcomeLines && !p.hasLines
}

// errReported is the result of a failure that needs no message.
const errReported Error = "the pipeline failed"

// flushInterval is the longest time that a line waits for the output.
const flushInterval = 50 * time.Millisecond

// Output is where the lines of a pipeline go.
type Output struct {
	Writer io.Writer
	// Report gets each error of the pipeline.
	Report func(error)
	// Tick is [time.Tick]. If it is nil, a line can wait for the end of the pipeline.
	Tick func(time.Duration) <-chan time.Time
}

// Write writes the lines of source. It ends at the first error of the Writer. A line
// does not wait for the end of source: the Writer has it after 50 ms.
func (o Output) Write(ctx context.Context, source Source) error { return o.print(ctx, source).err }

// print writes the lines as Write does, and returns the state after the last one.
func (o Output) print(ctx context.Context, source Source) printer {
	var ticks <-chan time.Time
	if o.Tick != nil {
		ticks = o.Tick(flushInterval)
	}
	p := printer{out: bufio.NewWriter(o.Writer), report: o.Report}
	lines := source.Stream(ctx)
	defer lines.Discard()
	for p.err == nil && !p.isEnded {
		p = p.next(lines, ticks)
	}
	return p
}

// printer writes lines to out and errors to report.
type printer struct {
	out    *bufio.Writer
	report func(error)
	// err is the first error of out.
	err       error
	hasLines  bool
	hasErrors bool
	isEnded   bool
}

// next writes the next line. At a tick and at the end it writes what out holds.
func (p printer) next(lines gloo.Stream[[]byte], ticks <-chan time.Time) printer {
	select {
	case item, isOpen := <-lines.Chan():
		if isOpen {
			return p.item(item)
		}
		p.isEnded = true
	case <-ticks:
	}
	p.err = p.out.Flush()
	return p
}

// item writes a line, or reports an error.
func (p printer) item(item rill.Try[[]byte]) printer {
	if item.Error != nil {
		p.report(item.Error)
		p.hasErrors = true
		return p
	}
	p.err = gloo.OutputWithTerminator(p.out, gloo.NewLine, item.Value)
	p.hasLines = true
	return p
}
