"""Replay original public commits. Never check out or execute external code."""
import collections
import json
import os
from pathlib import Path
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]
BASELINE = "f16383ee1caeee38c03c999c5d0a9a43d1c53c6d"


def run(*args, cwd, **kwargs):
    return subprocess.run(args, cwd=cwd, check=True, timeout=150, **kwargs)


def build(root, binary):
    run("go", "build", "-buildvcs=false", "-mod=vendor", "-o", binary,
        "./cmd/blindspot", cwd=root / "blindspot", env=dict(os.environ, GOPROXY="off"))


def classify(binary, repo, base, head):
    result = subprocess.run([binary, "check", "--strict", "--format", "json",
                             "--base", base, "--head", head],
                            cwd=repo, capture_output=True, timeout=60)
    if result.returncode not in (0, 1):
        raise RuntimeError((head, result.stdout, result.stderr))
    report = json.loads(result.stdout)
    issues = report.get("issues", [])
    if result.returncode != int(bool(issues)) or (not issues and report["status"] != "empty"):
        raise RuntimeError((head, report))
    for item in issues:
        if item["rule"] == "BS004" and (
            item["check"] != "lock-guard-tests" or not item.get("witness")
            or not all(path.endswith(".sql") for path in item["witness"])
        ):
            raise RuntimeError(("unexpected narrowing", head, item))
    return [item["rule"] for item in issues]


def replay(tmp):
    # Extract only our pinned pre-change Go sources from local history.
    previous = tmp / "previous"
    previous.mkdir()
    archive = tmp / "previous.tar"
    run("git", "archive", "-o", archive, BASELINE, "blindspot", cwd=ROOT)
    run("tar", "-xf", archive, cwd=previous)
    binaries = [tmp / "before", tmp / "after"]
    build(previous, binaries[0])
    build(ROOT, binaries[1])
    rows = json.loads(Path(__file__).with_name("history.json").read_text())
    counts = collections.Counter()
    mismatches = []
    for name, base, head, label in rows:
        repo = tmp / name
        if not repo.exists():
            repo.mkdir(parents=True)
            fmt = "sha256" if len(head) == 64 else "sha1"
            run("git", "init", "-q", f"--object-format={fmt}", cwd=repo)
            refs = sorted({rev for project, a, b, _ in rows if project == name for rev in (a, b)})
            run("git", "fetch", "-q", "--no-tags", "--depth=1",
                f"https://github.com/{name}.git", *refs, cwd=repo)
        # Require proof that the exact workflow changed before counting a negative.
        paths = run("git", "diff", "--name-only", "--no-renames", base, head, "--",
                    ".chainguard/ci.yaml", cwd=repo, stdout=subprocess.PIPE).stdout
        if not (repo / ".git").is_dir() or paths.strip() != b".chainguard/ci.yaml":
            raise RuntimeError(("missing workflow comparison", name, head))
        before, after = [classify(binary, repo, base, head) for binary in binaries]
        print("HISTORY", name, head, label, before, "->", after, flush=True)
        counts[label] += 1
        if label == "clean":
            counts["strict_before"] += bool(before)
            counts["strict_after"] += bool(after)
            counts["false_BS001_before"] += "BS001" in before
            counts["false_BS001_after"] += "BS001" in after
        expected = [] if label == "clean" else [label]
        if after != expected:
            mismatches.append((name, head, expected, after))
    print("SUMMARY", dict(counts), flush=True)
    if mismatches:
        raise RuntimeError(mismatches)


if __name__ == "__main__":
    with tempfile.TemporaryDirectory(prefix="blindspot-history-") as directory:
        replay(Path(directory))
