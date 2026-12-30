# Phase 8 verification

## Detector performance

Windows amd64, Intel Core i5-1135G7, Go 1.26.5. Each number is the median of five runs of the same benchmark with a 300 ms target. Both versions use the same set of filenames and require a BS001 finding. This measures one comparison of already parsed rules, excluding Git, YAML parsing, and process startup.

| Tracked paths | Before | After | Bytes allocated before | Bytes allocated after |
| ---: | ---: | ---: | ---: | ---: |
| 1,000 | 1.560 ms | 0.836 ms | 320,561 | 496 |
| 10,000 | 14.619 ms | 7.921 ms | 3,200,560 | 496 |
| 100,000 | 148.432 ms | 73.421 ms | 32,000,597 | 496 |

The matcher now splits each glob once, streams path segments and keeps states for up to 31 pattern segments on the stack. Longer patterns use a heap buffer. At 100,000 paths median allocations fell from 600,012 to 8 for this workload. Allocation totals measure cumulative bytes per comparison, not peak memory or a general bound. [Raw samples](windows.csv)

To repeat, run the command below from `blindspot/`. For the baseline use commit `c80c03b` with only [benchmark_test.go](../blindspot/internal/analysis/benchmark_test.go) copied into its corresponding package.

```sh
go test -run '^$' -bench '^BenchmarkPathInventory$' -benchmem -benchtime=300ms -count=5 ./internal/analysis
```

## Edge cases

The reference test independently expands each globstar over 2,160 combinations of patterns and paths. It covers zero-directory matches, repeated globstars, character classes, spaces, Unicode and hidden files. Additional tests exercise the 31/32-segment boundary and 100 nested directories. The Windows fuzz run completed 358,526 executions in ten seconds. Execution counts vary by machine.

The default check is quiet on an unborn branch with no commits. A missing explicit comparison base still fails. Existing tests cover root commits, missing shallow history, merge commits, renamed paths, unsupported conditions, malformed configuration and the complete regression/repair cycle.

```sh
go test -count=1 -coverpkg=./internal/... -coverprofile=coverage.out ./...
go tool cover -func=coverage.out
go test -fuzz=FuzzMatchPath -fuzztime=10s -parallel=2 ./internal/trigger
```

## End-to-end portability

[Recorded Ubuntu 24.04 run](https://github.com/PrinceXDev/blindspot/actions/runs/52771728704/job/163337938595) on `957df48`. Each median covers five real CLI executions for the planted BS001 regression, including startup, Git reads, parsing and JSON output. Fetch and build time are excluded. The [sample data](portability.json) lists every timing and the exact pair of paths selected. These are individual run measurements, not latency guarantees.

| Repository snapshot | Tracked paths | Median CLI time |
| --- | ---: | ---: |
| [gin-gonic/gin @ 83c3daf](https://github.com/gin-gonic/gin/tree/83c3daf63456e7c05774e27678c345cad2f11a8d) | 136 | 19.33 ms |
| [pallets/flask @ 49943b5](https://github.com/pallets/flask/tree/49943b5a94413a530761350f04e896f76e8d620e) | 236 | 18.25 ms |
| [axios/axios @ e9c14fc](https://github.com/axios/axios/tree/e9c14fc86c19d0ae803f6b4f0cb318e6c94b1787) | 545 | 20.11 ms |
| [BurntSushi/ripgrep @ 496a9db](https://github.com/BurntSushi/ripgrep/tree/496a9db8afade4e21334133af92fabff15f7cf4e) | 231 | 19.31 ms |
| [spring-projects/spring-petclinic @ 3be767b](https://github.com/spring-projects/spring-petclinic/tree/3be767b4d6ebde5e331302c546d31a3e6884737c) | 134 | 19.53 ms |
| [pnpm/pnpm @ f409230](https://github.com/pnpm/pnpm/tree/f409230a53af417636c0cc5ebfb1ece4cc34de6f) | 7949 | 46.98 ms |

Run `python3 benchmarks/portability.py` on Linux from the project root with Python 3.10+, Git, Go 1.24+ and HTTPS access to GitHub. It needs no tokens. This is a separate development job. The installed Chainguard Check still runs offline.

The harness fetches the six pinned snapshots into disposable repositories, imports their real Git indexes and builds a copy of Blindspot offline. Upstream code is never checked out or executed. The workflow and mixed-change regressions are synthetic local commits. No upstream PRs are opened. This tests portability of the analyzer, not the upstream projects' own test suites or Chainguard installations.

For each repository the harness checks an unchanged snapshot, initial installation, five deterministic failures, the corrected filter against the same base and a quiet default invocation. The expanded suite also tests a source rename, unmatched glob, narrowed allowlist, advisory downgrade and check removal. For each warning it verifies that normal mode exits 0 and strict mode exits 1 with identical evidence.
