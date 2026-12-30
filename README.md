# Blindspot

See how a documentation edit can silence a test that should run on a code change.

**Phase 3 preview.** The Go CLI and web demo replay one condition. The `changes` command compares committed Git snapshots. The `evaluate` command predicts path-based triggers for one workflow. Neither command measures test coverage or enforces a regression policy. The included Chainguard job tests the CLI itself.

## Reproduce the example

With Go 1.24 or later, run these commands from the repository root. The YAML parser is vendored with its licence and notice. Builds do not need a module download.

```sh
cd blindspot
go build -o blindspot ./cmd/blindspot
./blindspot version
./blindspot simulate --files payments/checkout.go
./blindspot simulate --files docs/refunds.md
./blindspot simulate --files payments/checkout.go,docs/refunds.md --format json
```

On Windows, build with `-o blindspot.exe` and run `.\blindspot.exe`. The last example intentionally exits with status 1.

The sample policy skips documentation-only changes. The expression `!changed(["docs/**"])` instead becomes false as soon as **any** changed file matches. The payment test then skips even when the change includes code.

| Input | Expected | Expression | Exit |
| --- | --- | --- | --- |
| Code | Run | Run | 0 |
| Docs | Skip | Skip | 0 |
| Code and docs | Run | Skip | 1 |

For a payment suite, use positive `when.changed` paths covering the service, shared dependencies and other inputs that require testing. See [Chainguard conditions](https://www.chainguard.dev/docs/chainguard/checks/configuration).

## Evaluate a workflow

From `blindspot/`, try the same payment change with and without a documentation edit.

```sh
./blindspot evaluate --config testdata/payments.yaml -- payments/checkout.go
./blindspot evaluate --config testdata/payments.yaml --format json -- payments/checkout.go docs/refunds.md
```

The first reports `run`. The second reports `skip` at line 8. Both return 0 because each prediction is conclusive. The command reads YAML without executing the configured commands.

From a repository root the default file is `.chainguard/ci.yaml`. For a directory layout, specify each file separately with `--config`. Supply repository-relative paths after `--`, one argument per file. Quote spaces. Output follows declaration order.

Supported inputs are version 1 workflows, unconditional checks, `when.changed` lists, and simple `changed()` calls with JSON string arrays and optional negation. Both conditions must match when combined. A whole `**` segment matches zero or more directories. Other segments use Go path patterns.

The evaluator predicts path eligibility only. It does not resolve job dependencies, expand matrices or reproduce the full scheduler. Explicit event triggers, requested runs and complex CEL expressions return `unknown` and exit 2. Invalid input also exits 2. Validate workflow syntax separately with `chainctl checks validate .`.

## Compare revisions

Install Git and run the compiled CLI from anywhere inside the repository. The paths in the report are relative to the Git root. On a PR, pass the actual base commit to see the whole change.

```sh
./blindspot changes --base origin/main --head HEAD --format json
```

`--base` takes precedence over `CHAINGUARD_BASE_REVISION`. Without either, Blindspot compares the selected head to its first parent. A root commit reports its files as added. An unborn branch, a missing revision or a missing parent in a shallow checkout produces an error. Fetch the required history and retry.

The comparison is a direct diff between the two resolved commits. It ignores staged, unstaged and untracked files. To inspect only branch work since divergence, supply the merge base explicitly. Git identifies renames at 50% similarity. A heavily rewritten file may appear as a deletion and an addition.

JSON fields include `base` (empty on the first commit), `head` and `changes`. Each entry has a repository-relative `path`, a `status` (added, modified, deleted, renamed or type_changed) and an `old_path` for renames. Text output quotes paths, including tabs and line breaks. Paths must be UTF-8.

`changes` returns 0 for a successful comparison, including an empty diff, and 2 for errors or a 30-second timeout. It never decides whether a change is a regression.

## Command reference

- `simulate --files PATH,PATH` accepts comma-separated repository-relative paths with forward slashes. It trims surrounding spaces and does not inspect file contents. Commas in filenames are unsupported.
- `check [--base REF] [--head REF]` inspects the working directory for configuration. With no relevant files it exits quietly. With configuration it returns 2 to prevent an unsupported analysis from passing. Use `changes` for revision comparisons.
- The changes, simulate and check commands accept `--format text` or `--format json`. JSON results contain `status`, `message` and optional `files`. Argument parsing errors go to stderr.
- `version` prints the preview version. Use `help` or per-command `--help` for usage.

## Verify the CLI

From `blindspot`, run `go vet ./...` and `go test -race ./...`. The race detector requires a supported C toolchain.

To run the development Check in another repository, copy `blindspot` and merge the `cli-tests` entry and Go package declaration from [ci.yaml](.chainguard/ci.yaml) into your Checks configuration. Preserve any existing checks. This job needs Go and Git, no secrets and no outbound hosts.

From the repository root, follow the [Checks setup guide](https://www.chainguard.dev/docs/chainguard/checks/getting-started), run `chainctl develop init` for first-time setup, then `chainctl checks validate .`. Push a feature branch, open a PR and inspect failures with `chainctl checks failures .`.

## Run the interactive demo

Use Node.js 24 and npm. From the repository root run:

```sh
cd web
npm ci
npm run dev
```

Open [localhost:3000](http://localhost:3000). Select **Code + docs** to see the mismatch. The page renders [sample CLI output](web/app/examples.json) locally. No repository data is uploaded.

Stop the development server before running `npm run lint`, `npm run build`, `npx playwright install chromium webkit` and `npm test`. Playwright starts the production server on port 3000 and checks desktop, phone and tablet profiles.

## Project status

This foundation predates Checkmate. Track the configuration evaluator, regression detection and a real failing-then-passing PR separately during the event. See the [rules](https://www.wemakedevs.org/hackathons/checkmate/rules) and [resources](https://www.wemakedevs.org/hackathons/checkmate/resources).

Licensed under [Apache 2.0](LICENSE).
