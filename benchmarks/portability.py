"""Exercise the CLI against pinned Git trees. No third-party builds or pushes."""

import json
import os
from pathlib import Path
import shutil
import statistics
import subprocess
import tempfile
import time


ROOT = Path(__file__).resolve().parents[1]
PROJECTS = [
    ("gin-gonic/gin", "83c3daf63456e7c05774e27678c345cad2f11a8d", "go"),
    ("pallets/flask", "49943b5a94413a530761350f04e896f76e8d620e", "py"),
    ("axios/axios", "e9c14fc86c19d0ae803f6b4f0cb318e6c94b1787", "js"),
    ("BurntSushi/ripgrep", "496a9db8afade4e21334133af92fabff15f7cf4e", "rs"),
    ("spring-projects/spring-petclinic", "3be767b4d6ebde5e331302c546d31a3e6884737c", "java"),
    ("pnpm/pnpm", "f409230a53af417636c0cc5ebfb1ece4cc34de6f", "ts"),
]


def exercise(repo, revision, ext, work):
    def git(*args, data=None):
        return subprocess.run(
            ["git", *args], cwd=work, input=data, stdout=subprocess.PIPE,
            timeout=120, check=True,
        ).stdout

    git("init", "-q")
    git("config", "user.name", "Portability fixture")
    git("config", "user.email", "fixture@example.invalid")
    git("fetch", "-q", "--no-tags", "--depth=1", f"https://github.com/{repo}.git", revision)
    assert git("rev-parse", "FETCH_HEAD").decode().strip() == revision
    # Only read the upstream tree into the index. No upstream code is checked out.
    git("read-tree", revision)
    paths = git("ls-files", "-z").decode().split("\0")[:-1]
    assert not any(p.startswith((".chainguard/", "blindspot/")) for p in paths)
    config = ".chainguard/ci.yaml"
    shutil.copytree(ROOT / "blindspot", work / "blindspot",
                    ignore=shutil.ignore_patterns("*.exe"))
    (work / ".chainguard").mkdir()
    (work / config).write_bytes((ROOT / config).read_bytes())
    binary = work / "verify"
    subprocess.run(
        ["go", "build", "-buildvcs=false", "-mod=vendor", "-o", binary, "./cmd/blindspot"],
        cwd=work / "blindspot", check=True, timeout=120,
        env={**os.environ, "GOPROXY": "off", "GOWORK": "off"},
    )

    def commit(parent, body):
        blob = git("hash-object", "-w", "--stdin", data=body).decode().strip()
        git("update-index", "--add", "--cacheinfo", f"100644,{blob},{config}")
        tree = git("write-tree").decode().strip()
        return git("commit-tree", tree, "-p", parent, "-m", "local fixture").decode().strip()

    def check(base, head, expected, *flags, status=None):
        start = time.perf_counter()
        result = subprocess.run(
            [binary, "check", *flags, "--base", base, "--head", head, "--format", "json"],
            cwd=work, capture_output=True, timeout=35,
        )
        duration = (time.perf_counter() - start) * 1000
        assert result.returncode == expected, (repo, result.stdout, result.stderr)
        report = json.loads(result.stdout)
        assert report["status"] == (status or ("regression" if expected else "empty")), report
        return report, duration

    check(revision, revision, 0)
    installed = (work / config).read_bytes().rstrip() + b"\n"
    prefix = installed + b"  upstream-tests:\n    cmd: true\n"
    positive = f'    when:\n      changed: ["**/*.{ext}"]\n'.encode()
    negative = b"""      expr: '!changed(["**/*.md"])'
"""
    base = commit(revision, prefix)
    broken = commit(base, prefix + positive + negative)
    fixed = commit(broken, prefix + positive)
    check(revision, base, 0)
    observed, times = [], []
    for _ in range(5):
        report, elapsed = check(base, broken, 1)
        observed.append(report)
        times.append(elapsed)
    assert all(item == observed[0] for item in observed)
    issue, = observed[0]["issues"]
    assert issue["rule"] == "BS001" and issue["check"] == "upstream-tests"
    first, second = issue["witness"]
    assert first in paths and first.endswith("." + ext)
    assert second in paths and second.endswith(".md")
    assert [row["after"] for row in issue["evidence"]] == ["run", "skip"]
    check(base, fixed, 0)
    git("update-ref", "HEAD", fixed)
    # Exercise real head and default parent resolution in the shallow clone.
    default = subprocess.run([binary, "check"], cwd=work, capture_output=True,
                             check=True, timeout=35)
    assert not default.stdout and not default.stderr
    # Independent branches off the fixed policy. Reuse existing tracked blobs.
    def warning(rule, head):
        normal, _ = check(fixed, head, 0, status="warning")
        strict, _ = check(fixed, head, 1, "--strict")
        assert normal["issues"] == strict["issues"]
        item, = normal["issues"]
        assert item["rule"] == rule and item["severity"] == "warning", item
        return item

    warning("BS003", commit(fixed, prefix + b"    when: {changed: ['never-matches-8/**']}\n"))
    assert any(p != first and p.endswith("." + ext) for p in paths)
    narrow = f"    when: {{changed: ['{first}']}}\n".encode()
    assert first not in warning("BS004", commit(fixed, prefix + narrow))["witness"]
    warning("BS005", commit(fixed, prefix + b"    advisory: true\n" + positive))
    removed = warning("BS006", commit(fixed, installed))
    assert removed["revision"] == fixed

    git("read-tree", fixed)
    entry = git("ls-files", "-s", "-z", "--", first).split(b"\t", 1)[0]
    mode, blob, _ = entry.decode().split()
    renamed = first + ".moved"
    assert renamed not in paths
    git("update-index", "--force-remove", "--", first)
    git("update-index", "--add", "--cacheinfo", f"{mode},{blob},{renamed}")
    moved = commit(fixed, prefix + positive)
    assert warning("BS002", moved)["witness"] == [first, renamed]

    print("PORTABILITY", json.dumps({
        "repo": repo, "revision": revision, "paths": len(paths),
        "rules": "BS001-BS006", "witness": issue["witness"], "median_ms": round(statistics.median(times), 2),
        "samples_ms": [round(ms, 2) for ms in times],
    }), flush=True)


if __name__ == "__main__":
    if not __debug__:
        raise SystemExit("Run without Python optimization to enable assertions")
    for project in PROJECTS:
        with tempfile.TemporaryDirectory(prefix="blindspot-") as directory:
            exercise(*project, Path(directory))
