package cli

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"
)

// problem is an error that tells a person what failed, why, and what to do.
type problem struct {
	what    string
	why     string
	fix     string
	example string
}

func (p problem) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "error: %s\n  why: %s\n  fix: %s", p.what, p.why, p.fix)
	if p.example != "" {
		fmt.Fprintf(&b, "\n\n    %s", p.example)
	}
	return b.String()
}

func printError(w io.Writer, err error) {
	var p problem
	if errors.As(err, &p) {
		fmt.Fprintln(w, p)
		return
	}
	fmt.Fprintf(w, "error: %v\n", err)
}

// noArgs refuses arguments that a command would otherwise ignore.
func noArgs(cmd *cobra.Command, args []string) error {
	if len(args) == 0 {
		return nil
	}
	return problem{
		what:    fmt.Sprintf("could not run %s", cmd.CommandPath()),
		why:     fmt.Sprintf("it takes no arguments, but got %q", strings.Join(args, " ")),
		fix:     "Run it on its own.",
		example: cmd.CommandPath(),
	}
}

func flagProblem(cmd *cobra.Command, err error) error {
	return problem{
		what:    fmt.Sprintf("could not run %s", cmd.CommandPath()),
		why:     err.Error(),
		fix:     "Check the option's spelling and value. This lists every option:",
		example: cmd.CommandPath() + " --help",
	}
}

// runGroup handles a command that only holds others: it shows help, or names
// the subcommand it does not have.
func runGroup(cmd *cobra.Command, args []string) error {
	if len(args) == 0 {
		return cmd.Help()
	}
	p := problem{
		what:    fmt.Sprintf("could not run %s %s", cmd.CommandPath(), args[0]),
		why:     fmt.Sprintf("%s has no command named %q", cmd.CommandPath(), args[0]),
		fix:     "This lists the commands it has:",
		example: cmd.CommandPath() + " --help",
	}
	cmd.SuggestionsMinimumDistance = 2
	if close := cmd.SuggestionsFor(args[0]); len(close) > 0 {
		p.fix = "Did you mean this?"
		p.example = cmd.CommandPath() + " " + close[0]
	}
	return p
}
