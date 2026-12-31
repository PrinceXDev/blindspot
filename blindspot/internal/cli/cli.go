// Package cli implements the command contract for Blindspot.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
	"time"

	"github.com/PrinceXDev/blindspot/internal/analysis"
	"github.com/PrinceXDev/blindspot/internal/git"
)

const usage = `Usage: blindspot <command> [options]
  evaluate  [--config FILE] [--failed CHECK] [--format text|json] -- PATH...
  changes   [--base REF] [--head REF] [--format text|json]
  check     [--strict] [--base REF] [--head REF] [--format text|json|patch]
  simulate  --files PATH,PATH [--format text|json]
  version

Preview: simulate models !changed(["docs/**"]). check compares committed workflow filters.`

type result struct {
	Repair  *analysis.Repair `json:"repair,omitempty"`
	Issues  []analysis.Issue `json:"issues,omitempty"`
	Status  string           `json:"status"`
	Message string           `json:"message"`
	Files   []string         `json:"files,omitempty"`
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
	var strict bool
	if cmd == "check" {
		opts.BoolVar(&strict, "strict", false, "fail on warnings and incomplete analysis")
		opts.StringVar(&base, "base", os.Getenv("CHAINGUARD_BASE_REVISION"), "base commit (default: Chainguard base or first parent)")
		opts.StringVar(&head, "head", "HEAD", "comparison head")
	} else {
		opts.StringVar(&files, "files", "", "comma-separated repository paths")
	}
	if err := opts.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if opts.NArg() != 0 || (*format != "text" && *format != "json" && !(cmd == "check" && *format == "patch")) {
		fmt.Fprintln(stderr, "unexpected argument or unsupported format")
		return 2
	}
	var r result
	if cmd == "simulate" {
		r = simulate(files)
	} else {
		opts.Visit(func(f *flag.Flag) {
			if f.Name == "base" && strings.TrimSpace(base) == "" {
				base = " "
			}
		})
		r = check(root, base, head)
		if strict && r.Status == "warning" {
			r.Status = "regression"
			r.Message = "Strict mode rejected warnings"
		}
	}
	var err error
	if *format == "patch" {
		if r.Repair != nil {
			_, err = io.WriteString(out, r.Repair.Patch)
		} else if r.Status != "empty" {
			if r.Status == "error" {
				fmt.Fprintln(stderr, r.Message)
			} else {
				fmt.Fprintln(stderr, "No verified repair. Review the findings manually.")
			}
			return 2
		}
	} else if *format == "json" {
		err = json.NewEncoder(out).Encode(r)
	} else if r.Status == "error" {
		_, err = fmt.Fprintln(stderr, r.Message)
	} else if len(r.Issues) > 0 {
		for _, issue := range r.Issues {
			location := issue.File
			if issue.Revision != "" {
				location = issue.Revision + ":" + location
			}
			_, err = fmt.Fprintf(out, "%s:%d [%s %s] %s: %s", location, issue.Line, issue.Severity, issue.Rule, issue.Check, issue.Message)
			if err == nil && len(issue.Evidence) == 0 && len(issue.Witness) > 0 {
				_, err = fmt.Fprintf(out, " %q", issue.Witness)
			}
			if err == nil {
				_, err = fmt.Fprintln(out)
			}
			for _, row := range issue.Evidence {
				if err != nil {
					break
				}
				_, err = fmt.Fprintf(out, "  %q  base=%s head=%s\n", row.Paths, row.Before, row.After)
			}
			if err != nil {
				break
			}
		}
	} else if r.Status != "empty" {
		_, err = fmt.Fprintln(out, r.Message)
	}
	if err == nil && *format == "text" && r.Repair != nil {
		fix := r.Repair
		_, err = fmt.Fprintf(out, "Verified suggestion for %q: remove %d line(s) starting at %s:%d. Restored %d witness(es). Review extra runs before applying. Use check --format patch with the same revisions.\n", fix.Check, fix.Count, fix.File, fix.First, fix.Restored)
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

// Bare mirrors have no .git directory. Verify the layout before allowing
// Git to resolve revisions so a missing checkout cannot yield a clean report.
func bareLayout(root fs.FS) bool {
	head, err := fs.Stat(root, "HEAD")
	if err != nil || !head.Mode().IsRegular() {
		return false
	}
	for _, dir := range []string{"objects", "refs"} {
		info, err := fs.Stat(root, dir)
		if err != nil || !info.IsDir() {
			return false
		}
	}
	return true
}

func check(root fs.FS, base, head string) result {
	if (base != "" && strings.TrimSpace(base) == "") || strings.TrimSpace(head) == "" {
		return result{Status: "error", Message: "both revisions must be nonempty"}
	}
	empty := result{Status: "empty", Message: "No relevant trigger changes"}
	if _, err := fs.Stat(root, ".git"); errors.Is(err, fs.ErrNotExist) && !bareLayout(root) {
		if _, err := fs.Stat(root, ".chainguard"); errors.Is(err, fs.ErrNotExist) && base == "" && head == "HEAD" {
			return empty
		}
		return result{Status: "error", Message: "run check from the repository root with Git history"}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	issues, repair, err := analysis.Review(ctx, git.Repository{Dir: "."}, base, head)
	if err != nil {
		return result{Status: "error", Message: err.Error()}
	}
	if len(issues) == 0 {
		return empty
	}
	r := result{Repair: repair, Status: "warning", Message: "Review path filters", Issues: issues}
	for _, issue := range issues {
		if issue.Severity == "error" {
			r.Status = "regression"
			r.Message = "Mixed change suppresses a check"
			if issue.Rule == "BS007" {
				r.Message = "Required input suppresses a downstream check"
			}
			break
		}
	}
	return r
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
