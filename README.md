# Blindspot

**Catch the test your next pull request will skip.**

[![Blindspot. Green CI. Skipped tests?](submission/cover.png)](submission/blindspot-hd.mp4)

[Watch the 1:46 demo](submission/blindspot-hd.mp4) · [Install the Check](#install-the-check) · [Review a repair](#review-a-repair) · [Public benchmarks](benchmarks/history.md) · [Apache 2.0](LICENSE)

A coding agent edits a CI filter. Every test passes. A week later, a developer changes payment code and updates the docs in the same PR. The payment tests quietly disappear.

Blindspot compares committed Chainguard workflows before merge. It shows maintainers a smallest set of tracked paths that exposes the skip, traces missing inputs through dependent jobs, and suggests a patch when it can verify the repair. It runs offline with **Go and Git**. It never executes the workflow under review.

![In the simulator, payment code runs tests. Adding documentation skips them.](submission/mixed-change.gif)

## See the failure and the fix

In [PR #11](https://github.com/PrinceXDev/blindspot/pull/11), the CLI suite passed on the PR itself. Blindspot found that a future change to `blindspot/cmd/blindspot/main.go` plus `LICENSE` would skip it.

| Experiment | What happened |
| --- | --- |
| [Planted change](https://github.com/PrinceXDev/blindspot/blob/4f8c17d05b581b7eb64ea147c2e2e106f2ff2d99/.chainguard/ci.yaml#L14) | A negative expression overrode the positive path filter. |
| [Native Chainguard failure](https://github.com/PrinceXDev/blindspot/runs/164023950638) | BS001 identified the condition at line 13 and proposed removing line 14. |
| [Generated repair](https://github.com/PrinceXDev/blindspot/commit/37df7f4badc695e90e79b21b5d450948cf5c4abb) | Git applied the one-line deletion. The CLI allowlist stayed intact. |
| [Same PR, both jobs green](https://github.com/PrinceXDev/blindspot/runs/164024374328) | The repaired workflow passed on Chainguard. |

```diff
   cli-tests:
     when:
       changed: ["blindspot/**", ".chainguard/ci.yaml"]
-      expr: '!changed(["LICENSE"])'
```

## Review a repair

Run the [installation steps](#install-the-check) first. From a clean checkout of the PR head, use Git Bash or a POSIX shell. Replace `origin/main` with the actual target when needed.

```sh
./blindspot-cli check --base origin/main --head HEAD
./blindspot-cli check --base origin/main --head HEAD --format patch > repair.diff
```

The Check keeps its normal exit status. A blocking finding returns **1** even when a patch was generated. A clean comparison emits nothing. An unsupported repair returns **2** in patch mode and leaves stdout empty. Review the diff and its context before applying it.

```sh
git apply --check repair.diff
git apply repair.diff
git diff -- .chainguard
chainctl checks validate .
```

Commit the reviewed change, then repeat the comparison with `--strict`. The CLI reads committed revisions only. It never modifies your index or working tree.

<details>
<summary>What does verified mean?</summary>

- Only BS001 and BS007 findings pointing to one check in one workflow are eligible. For missing artifacts the target is the upstream producer.
- The edit removes a standalone negated `changed()` expression and, if necessary, its empty `when` block. It preserves the rest of the parsed document. Existing targets must regain their original supported path predicates.
- Blindspot runs its comparison against the PR base and the broken head, then replays every reported file combination. Any remaining finding, incomplete analysis, or failed replay withholds the patch. Unsupported YAML forms such as aliases, flow-style conditions and comments on edited lines require manual review.
- Restoring eligibility can schedule more jobs, especially for new producers. Review cost and policy implications. Verification covers the modeled paths and conditions, not command success, deployment safety or every possible future file.

</details>

<details>
<summary>View the actual PR report</summary>

![The local viewer shows the two paths, run and skip decisions, and the suggested line to remove.](submission/report.png)

</details>

## Install the Check

Copy `blindspot/` including `vendor/` into your repository. Merge the `blindspot` job and the Go and Git package declarations from [.chainguard/ci.yaml](.chainguard/ci.yaml) into your existing configuration. The separate `cli-tests` job is only needed for development. No secrets or network access are required during execution.

From the repository root with Go 1.24+ and Git installed, build and compare two commits:

```sh
(cd blindspot && go build -mod=vendor -o ../blindspot-cli ./cmd/blindspot)
./blindspot-cli check --base origin/main --head HEAD --format json
```

Use the actual PR base or a local commit ID when origin/main is unavailable. On Chainguard, omit the flags to use `CHAINGUARD_BASE_REVISION`. The default outside CI is the first parent. Invoke from the repository root.

| ID | Signal | Result |
| --- | --- | --- |
| BS001 | A path runs in both versions. Adding a second path turns run into skip only in the proposed version. | Exit 1, or warning for advisory checks |
| BS002 | A rename loses a previously eligible check | Warning |
| BS003 | A changed filter no longer runs for any individual tracked project path | Warning |
| BS004 | An existing positive path filter loses some individual paths but still covers others. Shows up to three examples. | Warning |
| BS005 | A previously blocking check becomes advisory | Warning |
| BS006 | A check disappears or changes name. The source location refers to the base revision. | Warning |
| BS007 | A consumer loses a required input even though its own filter matches. | Exit 1, or warning for advisory consumers |

Warnings exit 0 by default. Use `check --strict` to exit 1 on warnings, including incomplete evaluation. Invalid workflows and missing revisions exit 2. For pull requests, literal presubmit triggers are supported alone or in lists with postsubmit and merge_queue. Other explicit triggers and unsupported predicates produce an explicit incomplete warning. A clean text run is silent. JSON contains status, message and optional issues with the workflow, line, check and witness paths.

Blindspot reads version 1 check definitions in direct .yaml files under `.chainguard/` and `.chainguard/ci/`. It skips reserved policy, identity, dependency and workspace files. Validate the configuration separately with chainctl. Bare Git mirrors support committed comparisons.

Blindspot matches checks by name across stable workflow files and Git-detected workflow renames. Newly added checks have no baseline. Removed names are reported for review, including intentional renames. Future scenarios use head paths outside `.chainguard/`. Only existing allowlists are eligible for BS004, so first-time scoping is not treated as lost coverage.

### How evidence works

Two path predicates per revision yield at most 16 distinct match states. A breadth-first search finds a shortest nonempty set that runs under both filters, then adds one path that causes only the new filter to skip. The search covers combinations of tracked paths for supported predicates. It does not run the job or account for runtime failures.

For example, a settlement test requires changes under both payments and ledger. A new filter skips a change if it includes documentation. Neither payment nor ledger alone establishes a regression. Together they run under both configurations. Adding a documentation edit leaves the base running and suppresses the proposed check.

### Inspect a report

Run `./blindspot-cli check --format json > report.json` from your Git root. Exit 1 still produces a usable report. In the web app, select **Report** and open that file. The browser reads it locally and displays up to 200 findings from a file up to 1 MiB. For BS001 the two rows show the triggering change and the same change with one extra file. The bundled sample was generated by the CLI from a disposable Git fixture.

Run the failure and repair cycle locally with `go test -v ./internal/cli -run TestCheckRevisionCycle` from `blindspot/`. This creates a disposable Git repository and uses the same base for the broken and repaired commits.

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

The evaluator models path eligibility and same-file prerequisites. Without `--failed`, explicit event triggers lack context. With `--failed`, the model assumes presubmit. Unresolved triggers, requested runs and complex CEL expressions return `unknown` and exit 2. Invalid input also exits 2. Validate workflow syntax separately with `chainctl checks validate .`.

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
- The changes, simulate and check commands accept `--format text` or `--format json`. The check command also accepts `--format patch`. The JSON schema depends on the command. Argument parsing errors go to stderr.
- `version` prints the preview version. Use `help` or per-command `--help` for usage.

## Verify the CLI

From `blindspot`, run `go vet ./...` and `go test -race ./...`. The race detector requires a supported C toolchain.

To run the development Check in another repository, copy `blindspot` and merge the `cli-tests` entry and Go package declaration from [ci.yaml](.chainguard/ci.yaml) into your Checks configuration. Preserve any existing checks. This job needs Go and Git, no secrets and no outbound hosts.

From the repository root, follow the [Checks setup guide](https://www.chainguard.dev/docs/chainguard/checks/getting-started), run `chainctl develop init` for first-time setup, then `chainctl checks validate .`. Push a feature branch, open a PR and inspect failures with `chainctl checks failures .`.

## Portability and performance

See [the verification report](benchmarks/README.md) for six pinned repositories, raw CLI timings, matcher benchmarks, edge cases and reproduction commands.

## Run the interactive demo

Use Node.js 24 and npm. From the repository root run:

```sh
cd web
npm ci
npm run dev
```

Open [localhost:3000](http://localhost:3000). Select **Code + docs** to see the mismatch. The page renders [sample CLI output](web/app/examples.json) locally. No repository data is uploaded.

Stop the development server before running `npm run lint`, `npm run build`, `npx playwright install chromium webkit` and `npm test`. Playwright starts the production server on port 3000 and checks desktop, phone and tablet profiles.

## More evidence

<details>
<summary>Artifact chains, offline replay and accuracy measurements</summary>

## Trace a missing build artifact

[PR #10](https://github.com/PrinceXDev/blindspot/pull/10) added a build and packaging step ahead of CLI tests. All three ran on the PR. The consumer's filter stayed the same, but the new build excluded changes to LICENSE. Combining a CLI edit with a license edit would leave the packager without input and silently remove the test.

[BS007 failure at line 32](https://github.com/PrinceXDev/blindspot/runs/163947940911) · [Repair](https://github.com/PrinceXDev/blindspot/commit/63ba4a0d1efe71fcb2e596461a6516d760da1ba3) · [Four passing jobs](https://github.com/PrinceXDev/blindspot/runs/163948155384)

From the repository root, replay the graph offline. No commands from the inspected workflow run.

```sh
cd blindspot
go test -mod=vendor -count=1 -v -run TestDependencyReplay ./internal/cli
go run -mod=vendor ./cmd/blindspot evaluate --config testdata/dependencies.yaml -- blindspot/main.go LICENSE
go run -mod=vendor ./cmd/blindspot evaluate --config testdata/dependencies.yaml --failed phase11-build -- blindspot/main.go
```

The first evaluation reports a missing artifact. The second assumes a selected job failed and traces blocked jobs. Both simulations exit 0 when the calculation succeeds. A missing, filtered or unknown failure target returns 2. The PR comparison exits 1 for a proven blocking regression.

| Upstream outcome | Ordering only (`needs`) | Required artifact (`inputs[].from`) |
| --- | --- | --- |
| Filter excludes producer | Consumer can still run | Consumer skips |
| Selected producer fails | Consumer blocked | Consumer blocked |

The table assumes the consumer's own filter matches and other prerequisites succeed. See the [ordering control](https://github.com/PrinceXDev/blindspot/runs/163946041631) and [failure and missing-input control](https://github.com/PrinceXDev/blindspot/runs/163946567951). Git inputs from other repositories do not create job edges. Invalid graphs with cycles or missing checks return 2.

BS007 requires the full base input chain to be eligible and the proposed consumer's own conditions to match. It finds a shortest set of tracked paths that excludes a required producer. The report includes the input edge line, producer location and an ordered chain. BS001–BS004 still describe individual job filters. Blindspot does not predict command failures, validate artifact contents or expand variations. Use chainctl for schema validation.

The search projects each consumer onto its same-file artifact ancestors, combines path matches by breadth-first search and deduplicates equivalent states. Limits per comparison are 128 combined nodes, 4,096 path classes or states, and 65,536 transitions. Exceeding a limit or encountering unsupported conditions reports incomplete analysis. The [reference test](blindspot/internal/analysis/dependencies_test.go) checks 4,375 small synthetic cases against an exhaustive search.

## Replay the live failure

A PR can pass its own tests while changing which future PRs get tested. In [PR #8](https://github.com/PrinceXDev/blindspot/pull/8), adding `expr: '!changed(["LICENSE"])'` to the existing positive CLI filter left the current CLI tests green. Blindspot failed the PR at [line 13](https://github.com/PrinceXDev/blindspot/blob/d4ac65261ba554b45e01b84edffccb1a7b4f6567/.chainguard/ci.yaml#L13).

| Future change | Base | Proposed | Repaired |
| --- | --- | --- | --- |
| `blindspot/cmd/blindspot/main.go` | Run | Run | Run |
| Same file plus `LICENSE` | Run | Skip | Run |

1. Open the [native job log](https://github.com/PrinceXDev/blindspot/runs/163351947141) to see the two paths and exit 1. The [run summary](https://github.com/PrinceXDev/blindspot/runs/163351742197) shows the CLI tests passed.
2. Inspect the [one-line repair](https://github.com/PrinceXDev/blindspot/commit/5552234e9802f869e2c10ab1e1b6c2ea5b153932). The original positive filter remains in place.
3. Check the [repaired run](https://github.com/PrinceXDev/blindspot/runs/163352469393). Both jobs passed against the same base.

The first attempt excluded README.md while changing README.md. [Chainguard stopped that PR before execution](https://github.com/PrinceXDev/blindspot/runs/163351204012). Using an untouched file isolates the future scheduling problem.

### Offline demo

From the repository root with Go 1.24+ and Git, run the following in a fresh terminal. The test creates a temporary Git history with the same workflow and checks the CLI's JSON, paths, line, decisions and exit codes. No sign-in or network is needed.

```sh
cd blindspot
go test -mod=vendor -count=1 -v -run TestLicenseReplay ./internal/cli
go test -mod=vendor -count=1 -v -run TestAdversarialMatrix ./internal/analysis
```

The replay logs exit 1 for the broken revision and exit 0 for the repair. The test itself succeeds only when both verdicts match. To inspect the actual commits in a clone containing PR #8 history, run these separately from the repository root after building the CLI below.

```sh
./blindspot-cli check --base 8f43405009f8702b6c4f6c7c31b0774f7f5ae4b3 --head d4ac65261ba554b45e01b84edffccb1a7b4f6567 --format json
./blindspot-cli check --base 8f43405009f8702b6c4f6c7c31b0774f7f5ae4b3 --head 5552234e9802f869e2c10ab1e1b6c2ea5b153932 --format json
```

### How often did BS001 raise a false alarm?

The [matrix](blindspot/internal/analysis/adversarial_test.go) pairs 13 policies in both directions, including unchanged policies, over all 63 nonempty inventories of six filenames. Hand-labelled file membership and exhaustive subset enumeration supply the expected answer independently of the matcher. Each finding must also carry a shortest valid witness.

| Expected BS001 | Reported | Absent |
| --- | ---: | ---: |
| Yes | 1,322 | 0 |
| No | 0 | 9,325 |

The observed false-positive rate was 0/9,325 and the miss rate was 0/1,322. These are synthetic, correlated cases for BS001 only. They do not estimate production rates or score advisory rules. Cases include overlapping filters, duplicate patterns, hidden paths, Unicode, commas, sibling prefixes and two prerequisites. Malformed conditions are tested separately and reported as incomplete.

</details>

## Project and license

Built by [PrinceXDev](https://github.com/PrinceXDev) for maintainers reviewing CI changes. [Checkmate notes and feedback](submission/README.md) distinguish the pre-event work from the official competition window. See the [Chainguard Checks documentation](https://www.chainguard.dev/docs/chainguard/checks) and [example collection](https://github.com/erikaheidi/checks-examples).

Licensed under [Apache 2.0](LICENSE).
