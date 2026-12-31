# Public workflow edits

We replayed 19 original parent-to-commit comparisons from 10 public repositories. We selected non-merge edits to existing `.chainguard/ci.yaml` files from GitHub searches for that filename and changed-path filters. The [manifest](history.json) pins both revisions and the expected result. Labels describe scheduling differences, not whether the author made a mistake.

| Comparison-level result | Before | After |
| --- | ---: | ---: |
| BS001 alarms on 12 reviewed negatives | 0 | 0 |
| Strict failures on those 12 due to incomplete analysis | 3 | 0 |
| Intentional coverage narrowing reported (BS004) | 1 | 1 |
| Removed checks reported (BS006) | 2 | 2 |
| Unresolved requested-run conditions | 4 | 4 |

### How we reviewed the results

- The 12 negatives include script and package edits, new checks and extensions to post-merge execution that preserve PR eligibility. [Adding postsubmit](https://github.com/bvboe/gh-actions-test/commit/f4afcc5a79b0b8340f6c79028cf3fa89574ec7fa) and [two edits to a build workflow](https://github.com/Bonn93/unifi-time-machine/commit/ed506b1b2b77d6c1d74c7591271ded21c6832739) previously produced ten incomplete warnings across three commits. Default mode already passed. Strict mode now passes as well.
- The initial review missed a [deliberate removal of the SQL glob](https://github.com/Raghav-Code-dt/lock-guard/commit/81750fa9ff03b031def1520a14309709aa39356c). We corrected the label after inspecting the diff. Both detectors identified the narrowing. The benchmark requires SQL witnesses. This is a valid warning that a maintainer may accept, not a blocking regression by default.
- [CanaryCage](https://github.com/divyam2356/chainguard-checkmate/commit/e4222b19636c6e1c0a2aa61c91ea864637a9a37e) and [Chainguard demos](https://github.com/fastcast-dev/chainguard-demos/commit/223b289685ad837d7ee885436019d66a1bf4a3ec) removed named jobs. Four other edits involve `when.requested`. Those are incomplete and excluded from the negative denominator.

This is a small convenience sample with repeated repositories and a corrected label. No confirmed natural BS001 positive was present. It cannot establish recall or a production false-positive rate. The synthetic matrix and live planted PR test that separate question.

### Reproduce

From a full Blindspot clone containing `f16383ee1caeee38c03c999c5d0a9a43d1c53c6d`, run `python3 benchmarks/history.py` with Python 3, Go 1.24+, Git with SHA-256 repository support, tar and access to github.com. CI runs this separately from the offline Check.

The script builds our previous and current CLIs from vendored sources. It fetches external objects without checking out their files or running their code. It verifies each workflow diff before counting outcomes and fails on unexpected verdicts. Missing upstream revisions are errors. A bare-mirror experiment initially returned empty reports without analysis. Those results were discarded. The regression suite now separately verifies bare mirrors with a known positive.
