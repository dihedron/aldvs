// Package version is the "version" command.
package version

import (
	"fmt"
	"os"

	"github.com/dihedron/aldvs/internal/cli"
	"github.com/dihedron/aldvs/pkg/metadata"
)

// Version prints information about the application, in one line or, with
// --verbose, in full.
type Version struct {
	cli.Holder
	Verbose bool `short:"v" long:"verbose" description:"Print verbose information about the application."`
}

// Execute implements flags.Commander.
func (c *Version) Execute([]string) error {
	env, err := c.Env()
	if err != nil {
		return err
	}
	if c.Verbose {
		metadata.PrintFull(env.Stdout)
	} else {
		metadata.Print(env.Stdout)
	}
	// an unstamped build may pretend to be another version (B-40): say so
	if a := os.Getenv("ALDVS_ASSUME_VERSION"); a != "" && !metadata.Stamped() {
		_, _ = fmt.Fprintf(env.Stdout, "(assumed %s)\n", a)
	}
	return nil
}
