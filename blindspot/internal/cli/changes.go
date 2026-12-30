package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/PrinceXDev/blindspot/internal/git"
)

func changes(args []string, out, stderr io.Writer) int {
	flags := flag.NewFlagSet("changes", flag.ContinueOnError)
	flags.SetOutput(stderr)
	base := flags.String("base", os.Getenv("CHAINGUARD_BASE_REVISION"), "base commit (default: Chainguard base or head's first parent)")
	head := flags.String("head", "HEAD", "commit to inspect")
	format := flags.String("format", "text", "text or json")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	blankBase := false
	flags.Visit(func(f *flag.Flag) {
		if f.Name == "base" && strings.TrimSpace(*base) == "" {
			blankBase = true
		}
	})
	if blankBase || flags.NArg() != 0 || (*format != "json" && *format != "text") {
		fmt.Fprintln(stderr, "invalid changes arguments; see changes --help")
		return 2
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	report, err := (git.Repository{Dir: "."}).Compare(ctx, *base, *head)
	if err == nil {
		if *format == "json" {
			err = json.NewEncoder(out).Encode(report)
		} else {
			for _, change := range report.Changes {
				path := fmt.Sprintf("%q", change.Path)
				if change.OldPath != "" {
					path = fmt.Sprintf("%q -> %s", change.OldPath, path)
				}
				if _, err = fmt.Fprintf(out, "%s %s\n", change.Status, path); err != nil {
					break
				}
			}
		}
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	return 0
}
