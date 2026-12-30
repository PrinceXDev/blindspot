// Package cli implements the command contract for Blindspot.
package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"strings"
)

const usage = `Usage: blindspot <command> [options]
  evaluate  [--config FILE] [--format text|json] -- PATH...
  changes   [--base REF] [--head REF] [--format text|json]
  check     [--base REF] [--head REF] [--format text|json]
  simulate  --files PATH,PATH [--format text|json]
  version

Preview: simulate models !changed(["docs/**"]). Automatic regression detection is pending.`

type result struct {
	Status  string   `json:"status"`
	Message string   `json:"message"`
	Files   []string `json:"files,omitempty"`
}

// Run keeps process exit and global streams outside the command handlers.
func Run(root fs.FS, args []string, out, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	cmd := args[0]
	switch cmd {
	case "help", "--help", "-h", "version":
		if len(args) != 1 {
			fmt.Fprintln(stderr, "unexpected arguments")
			return 2
		}
		if cmd == "version" {
			fmt.Fprintln(out, "blindspot 0.1.0-dev")
		} else {
			fmt.Fprintln(out, usage)
		}
		return 0
	case "evaluate":
		return evaluate(root, args[1:], out, stderr)
	case "changes":
		return changes(args[1:], out, stderr)
	case "check", "simulate":
	default:
		fmt.Fprintf(stderr, "unknown command %q\n", cmd)
		return 2
	}
	opts := flag.NewFlagSet(cmd, flag.ContinueOnError)
	opts.SetOutput(stderr)
	format := opts.String("format", "text", "text or json")
	var files, base, head string
	if cmd == "check" {
		opts.StringVar(&base, "base", "HEAD^", "planned comparison base")
		opts.StringVar(&head, "head", "HEAD", "planned comparison head")
	} else {
		opts.StringVar(&files, "files", "", "comma-separated repository paths")
	}
	if err := opts.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if opts.NArg() != 0 || (*format != "text" && *format != "json") {
		fmt.Fprintln(stderr, "unexpected argument or unsupported format")
		return 2
	}
	var r result
	if cmd == "simulate" {
		r = simulate(files)
	} else {
		r = check(root, base, head)
	}
	var err error
	if *format == "json" {
		err = json.NewEncoder(out).Encode(r)
	} else if r.Status == "error" {
		_, err = fmt.Fprintln(stderr, r.Message)
	} else if r.Status != "empty" {
		_, err = fmt.Fprintln(out, r.Message)
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if r.Status == "error" {
		return 2
	}
	if r.Status == "regression" {
		return 1
	}
	return 0
}

func check(root fs.FS, base, head string) result {
	if strings.TrimSpace(base) == "" || strings.TrimSpace(head) == "" {
		return result{Status: "error", Message: "both revisions must be nonempty"}
	}
	for _, pattern := range []string{".chainguard/*.yaml", ".chainguard/*.yml", ".chainguard/ci/*.yaml", ".chainguard/ci/*.yml"} {
		matches, err := fs.Glob(root, pattern)
		if err != nil {
			return result{Status: "error", Message: err.Error()}
		}
		for _, name := range matches {
			if name == ".chainguard/develop.yaml" {
				continue
			}
			return result{Status: "error", Message: name + ": repository analysis unavailable in this preview"}
		}
	}
	return result{Status: "empty", Message: "No check configuration found in the working directory"}
}

// simulate compares the sample docs-only policy with a negated change filter.
func simulate(input string) result {
	paths := strings.Split(input, ",")
	var docs, other bool
	for i, p := range paths {
		p = strings.TrimSpace(p)
		if !fs.ValidPath(p) || p == "." || strings.ContainsAny(p, "\\:\x00") {
			return result{Status: "error", Message: "provide comma-separated repository-relative files with --files"}
		}
		paths[i] = p
		if strings.HasPrefix(p, "docs/") {
			docs = true
		} else {
			other = true
		}
	}
	r := result{Status: "run", Message: "Sample: tests run", Files: paths}
	if docs {
		r.Status = "skip"
		r.Message = "Sample: documentation-only change skips tests"
	}
	if docs && other {
		r.Status = "regression"
		r.Message = "Sample: adding documentation skips tests for a mixed change. Use positive source paths."
	}
	return r
}
