// Package command is the command line of aldvs: the root commands and the
// function that runs them and turns the outcome into an exit code.
package command

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"

	"github.com/jessevdk/go-flags"

	"github.com/dihedron/aldvs/internal/cli"
	"github.com/dihedron/aldvs/internal/command/asg"
	"github.com/dihedron/aldvs/internal/command/completion"
	"github.com/dihedron/aldvs/internal/command/document"
	"github.com/dihedron/aldvs/internal/command/lang"
	"github.com/dihedron/aldvs/internal/command/renderer"
	"github.com/dihedron/aldvs/internal/command/theme"
	"github.com/dihedron/aldvs/internal/command/version"
	"github.com/dihedron/aldvs/internal/renderers"
)

// Exit codes (specification FR-31).
const (
	ExitOK      = 0
	ExitFailure = 1
	ExitUsage   = 2
)

// Commands is the set of root commands, in the form <object> <verb>.
type Commands struct {
	// Version is documented here for --help; RunWith turns a leading
	// --version into the version command, so that --version -v is verbose.
	Version    bool                  `long:"version" description:"Print program version information (same as the version command)."`
	VersionCmd version.Version       `command:"version" alias:"v" description:"Print program version information."`
	Document   document.Document     `command:"document" description:"Documents: convert to an output format, parse to the tree."`
	Renderer   renderer.Renderer     `command:"renderer" description:"The output formats: list, show."`
	ASG        asg.ASG               `command:"asg" description:"The AsciiDoc Language ASG: the TCK adapter."`
	Completion completion.Completion `command:"completion" description:"Print the completion script of a shell: bash, fish, powershell or zsh."`
	Lang       lang.Lang             `command:"lang" description:"Language packs of the labels: list, dump, check."`
	Theme      theme.Theme           `command:"theme" description:"Themes of the output formats: dump the default one, check yours."`
}

// Run runs the command line args (without the program name) with the
// built-in renderers and returns the exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	reg, err := renderers.New()
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "aldvs: %v\n", err)
		return ExitFailure
	}
	return RunWith(args, &cli.Env{Registry: reg, Stdin: os.Stdin, Stdout: stdout, Stderr: stderr})
}

// RunWith is Run with the environment given: tests use it with fake
// renderers. Diagnostics and logs go to standard error only (FR-32).
func RunWith(args []string, env *cli.Env) int {
	slog.SetDefault(slog.New(slog.NewTextHandler(env.Stderr, nil)))
	if len(args) > 0 && args[0] == "--version" {
		args = append([]string{"version"}, args[1:]...)
	}
	var options Commands
	parser := flags.NewParser(&options, flags.HelpFlag|flags.PassDoubleDash)
	parser.CommandHandler = func(cmd flags.Commander, args []string) error {
		if cmd == nil {
			return nil
		}
		if c, ok := cmd.(interface{ SetEnv(*cli.Env) }); ok {
			c.SetEnv(env)
		}
		if c, ok := cmd.(interface{ SetParser(*flags.Parser) }); ok {
			c.SetParser(parser)
		}
		return cmd.Execute(args)
	}
	if _, err := parser.ParseArgs(args); err != nil {
		var fe *flags.Error
		if errors.As(err, &fe) {
			if fe.Type == flags.ErrHelp {
				_, _ = fmt.Fprintln(env.Stdout, fe.Message)
				return ExitOK
			}
			_, _ = fmt.Fprintf(env.Stderr, "aldvs: %v\n", fe.Message)
			return ExitUsage
		}
		_, _ = fmt.Fprintf(env.Stderr, "aldvs: %v\n", err)
		return ExitFailure
	}
	return ExitOK
}
