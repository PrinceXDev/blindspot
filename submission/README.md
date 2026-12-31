# Checkmate rehearsal

**Track 02 · Keep Your Agent in Check**

Blindspot helps maintainers review CI filters written by agents. A green PR can silently disable a test on a future change. Blindspot compares the two committed workflows, finds a minimal set of real paths that exposes the difference, and identifies the line to repair. It predicts scheduling. It does not inspect individual test bodies.

## Evidence

- [Watch the 56-second captioned replay](demo.mp4). This reconstruction uses the actual Chainguard job log.
- [December rehearsal PR #8](https://github.com/PrinceXDev/blindspot/pull/8) · [failed job](https://github.com/PrinceXDev/blindspot/runs/163351947141) · [one-line repair](https://github.com/PrinceXDev/blindspot/commit/5552234e9802f869e2c10ab1e1b6c2ea5b153932) · [passing run](https://github.com/PrinceXDev/blindspot/runs/163352469393)
- [Install](../README.md#install-the-check) · [Apache 2.0](../LICENSE) · [public history benchmark](../benchmarks/history.md)

## Feedback on Checks

The base revision and per-job logs made it possible to reproduce a failure with two exact filenames. The native self-deselection safeguard also caught a PR that excluded its own README edit. That was useful, but the run stopped before our job could explain the broader risk. Showing the base and proposed file matches alongside that safeguard would make the fix easier to discover.

## During January 28–31 IST

This is pre-event work. Preserve this baseline and identify substantial event-week changes separately. A candidate is an explanation of eligibility lost through a dependency chain, with an independent test corpus. Verify the event rules again before recording.

1. Publish the new work and run the Check on a fresh PR during the event. Capture a failed job and a passing repair on the same PR, with the base unchanged. Keep the failing commit reachable.
2. Replace the rehearsal with the event PR and a public video of at most three minutes showing who benefits, the failure, the fix and the green result. Document the new work and any setup changes in the second repository.
3. Verify the repository, video, PR and run links while signed out. Include feedback and submit before the end of January 31 IST.

[Rules](https://www.wemakedevs.org/hackathons/checkmate/rules) · [Resources](https://www.wemakedevs.org/hackathons/checkmate/resources) · [Checks configuration](https://www.chainguard.dev/docs/chainguard/checks/configuration)
