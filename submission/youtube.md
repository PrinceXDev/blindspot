# YouTube upload

## Title

Your CI Passed. Did the Tests Run? | Blindspot for Chainguard Checks

## Description

One extra file can make a test disappear while CI stays green.

Blindspot helps maintainers review changes to CI filters, including edits made by coding agents. In this demo, a real Chainguard pull request passes its CLI tests. Blindspot finds the two-file change that would skip them next time, suggests a one-line repair and verifies it against both revisions. I apply the patch and show the same pull request passing.

The second example follows a missing build artifact through a three-job dependency chain.

00:00 Can a green PR hide a regression?
00:17 Add one file and watch the test disappear
00:32 The real filter change in PR #11
00:52 Inspect the report and verify the patch
01:13 Both Chainguard checks pass
01:30 Trace a missing build artifact

Source code
https://github.com/PrinceXDev/blindspot

Failure and repair
https://github.com/PrinceXDev/blindspot/pull/11

Failed run
https://github.com/PrinceXDev/blindspot/runs/164023950638

Passing run
https://github.com/PrinceXDev/blindspot/runs/164024374328

Dependency example
https://github.com/PrinceXDev/blindspot/pull/10

Built with Go and Git. Offline analysis. Apache 2.0.

#Chainguard #Golang #DevTools
