package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"strings"

	"github.com/PrinceXDev/blindspot/internal/trigger"
)

func evaluate(root fs.FS, args []string, out, stderr io.Writer) int {
	flags := flag.NewFlagSet("evaluate", flag.ContinueOnError)
	flags.SetOutput(stderr)
	config := flags.String("config", ".chainguard/ci.yaml", "repository-relative workflow file")
	failed := flags.String("failed", "", "assume this presubmit check failed")
	format := flags.String("format", "text", "text or json")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() == 0 || (*format != "text" && *format != "json") {
		fmt.Fprintln(stderr, "usage: blindspot evaluate [--config FILE] [--failed CHECK] [--format text|json] -- PATH...")
		return 2
	}
	for _, file := range flags.Args() {
		if !fs.ValidPath(file) || file == "." || strings.ContainsAny(file, "\\\x00") {
			fmt.Fprintf(stderr, "invalid path %q\n", file)
			return 2
		}
	}
	data, err := fs.ReadFile(root, *config)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	var findings []trigger.Finding
	if *failed != "" {
		findings, err = trigger.EvaluateFailure(*config, data, flags.Args(), *failed)
	} else {
		findings, err = trigger.Evaluate(*config, data, flags.Args())
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	exit := 0
	for _, f := range findings {
		if f.Decision == trigger.Unknown {
			exit = 2
		}
		if *format == "text" {
			if _, err := fmt.Fprintf(out, "%s:%d %s %s %s\n", f.File, f.Line, f.Check, f.Decision, f.Reason); err != nil {
				fmt.Fprintln(stderr, err)
				return 2
			}
		}
	}
	if *format == "json" {
		if err := json.NewEncoder(out).Encode(findings); err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
	}
	return exit
}
