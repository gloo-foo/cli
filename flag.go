package cli

import (
	"strings"

	gloo "github.com/gloo-foo/framework"
	urf "github.com/urfave/cli/v3"
)

// Long is the long name of a flag, without the dashes.
type Long string

// Short is the letter of a flag, without the dash. It is empty if there is none.
type Short string

// Usage is the help text of a flag.
type Usage string

// Flag connects one flag of a program to an option of its command.
//
// A flag is off until the arguments or the environment set it. The variable of the
// flag "number-format" of the program "nl" is YUP_NL_NUMBER_FORMAT.
//
// The options of a call are in the order of the [Program], and not in the order of
// the arguments.
type Flag[S any] struct {
	declare func(description) urf.Flag
	options func(*urf.Command, Long) ([]gloo.Option[S], error)
	long    Long
	short   Short
	usage   Usage
	isBool  bool
}

// description is what each kind of flag has.
type description struct {
	name     string
	usage    string
	variable string
	aliases  []string
}

// Value is the text of a flag, as the user wrote it.
type Value string

// Bool is a flag without a value. It selects option.
func Bool[T gloo.Option[S], S any](long Long, short Short, usage Usage, option T) Flag[S] {
	return Flag[S]{
		long: long, short: short, usage: usage, isBool: true,
		declare: declareBool,
		options: func(c *urf.Command, long Long) ([]gloo.Option[S], error) {
			if !c.Bool(string(long)) {
				return nil, nil
			}
			return []gloo.Option[S]{option}, nil
		},
	}
}

// Switch is a flag without a value and without an option. [Invocation.Has] reports
// it to the [Build].
func Switch[S any](long Long, short Short, usage Usage) Flag[S] {
	return Flag[S]{
		long: long, short: short, usage: usage, isBool: true, declare: declareBool,
		options: func(*urf.Command, Long) ([]gloo.Option[S], error) { return nil, nil },
	}
}

// Int is a flag with a number. The option is the number as a T.
func Int[T interface {
	~int
	gloo.Option[S]
}, S any](long Long, short Short, usage Usage,
) Flag[S] {
	return Flag[S]{
		long: long, short: short, usage: usage,
		declare: func(d description) urf.Flag {
			return &urf.IntFlag{
				Name:        d.name,
				Aliases:     d.aliases,
				Usage:       d.usage,
				Sources:     urf.EnvVars(d.variable),
				Value:       0,
				HideDefault: true,
			}
		},
		options: whenSet(func(c *urf.Command, long Long) ([]gloo.Option[S], error) {
			return []gloo.Option[S]{T(c.Int(string(long)))}, nil
		}),
	}
}

// Text is a flag with a text. The option is the text as a T.
func Text[T interface {
	~string
	gloo.Option[S]
}, S any](long Long, short Short, usage Usage,
) Flag[S] {
	return Parsed(long, short, usage, func(text Value) (gloo.Option[S], error) { return T(text), nil })
}

// Parsed is a flag with a text that parse makes into an option.
func Parsed[S any](long Long, short Short, usage Usage, parse func(Value) (gloo.Option[S], error)) Flag[S] {
	return Flag[S]{
		long: long, short: short, usage: usage,
		declare: func(d description) urf.Flag {
			return &urf.StringFlag{
				Name:    d.name,
				Aliases: d.aliases,
				Usage:   d.usage,
				Sources: urf.EnvVars(d.variable),
				Value:   "", HideDefault: true,
			}
		},
		options: whenSet(func(c *urf.Command, long Long) ([]gloo.Option[S], error) {
			option, err := parse(Value(c.String(string(long))))
			if err != nil {
				return nil, ErrFlag.With(err, "--"+string(long))
			}
			return []gloo.Option[S]{option}, nil
		}),
	}
}

// List is a flag with a text that can occur more than once. Each text is an option.
func List[T interface {
	~string
	gloo.Option[S]
}, S any](long Long, short Short, usage Usage,
) Flag[S] {
	return Flag[S]{
		long: long, short: short, usage: usage,
		declare: func(d description) urf.Flag {
			return &urf.StringSliceFlag{
				Name:    d.name,
				Aliases: d.aliases,
				Usage:   d.usage,
				Sources: urf.EnvVars(d.variable),
			}
		},
		options: func(c *urf.Command, long Long) ([]gloo.Option[S], error) {
			texts := c.StringSlice(string(long))
			options := make([]gloo.Option[S], len(texts))
			for i, text := range texts {
				options[i] = T(text)
			}
			return options, nil
		},
	}
}

// whenSet gives no option for a flag that is not set.
func whenSet[S any](
	options func(*urf.Command, Long) ([]gloo.Option[S], error),
) func(*urf.Command, Long) ([]gloo.Option[S], error) {
	return func(c *urf.Command, long Long) ([]gloo.Option[S], error) {
		if !c.IsSet(string(long)) {
			return nil, nil
		}
		return options(c, long)
	}
}

// declareBool returns a flag without a value for the flag library.
func declareBool(d description) urf.Flag {
	return &urf.BoolFlag{Name: d.name, Aliases: d.aliases, Usage: d.usage, Sources: urf.EnvVars(d.variable)}
}

// describe returns the description of a flag of a program.
func describe(program Name, long Long, short Short, usage Usage) description {
	variable := strings.ToUpper(strings.ReplaceAll("yup_"+string(program)+"_"+string(long), "-", "_"))
	d := description{name: string(long), usage: string(usage), variable: variable}
	if short != "" {
		d.aliases = []string{string(short)}
	}
	return d
}
