#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""fork_hook_audit.py — which fork-added lines a sync dropped.

A rebase replays the fork's commits onto a newer upstream. Upstream's own
refactors take their conflicts to the person resolving them, but a line the
fork added next to code upstream later rewrote can also vanish with no
conflict at all: the replay applies, the hook is gone, and only a failing
test says so later. This lists those lines.

Usage:
    python tools/fork_hook_audit.py <previous-release> [<new-tree>] [-v] [--all]

    <previous-release>  the fork's last release commit (its merge base with
                        origin/main is the upstream it sat on)
    <new-tree>          the tree to audit; default HEAD
    -v                  also list lost comment and blank lines per hunk
    --all               also list hunks upstream refactored (default: only
                        the silent ones, whose context upstream left intact)

Each hunk is one run of fork-added lines that the new tree no longer has.
"silent" means the fork's lines before and after the run still stand next to
each other in the new tree: the context survived, so the lines were dropped
by a conflict resolution rather than rewritten by upstream, and belong back
where they were. "refactored" means upstream changed the neighbourhood too,
so the hook has to be hung on upstream's new structure by hand.

Fork-only files of the previous release that the new tree no longer has are
listed first. Every finding is a question, not a verdict: a line can be gone
because upstream replaced the fork's feature with its own (the Xshell folder
import, for instance), and the answer is a look at the neighbourhood.

Read-only: runs git only.
"""
import collections
import io
import subprocess
import sys
import sysconfig

sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding="utf-8", errors="replace")


def git(*args):
    result = subprocess.run(["git"] + list(args), stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    if result.returncode != 0:
        sys.stderr.write("git %s failed: %s\n" % (" ".join(args), result.stderr.decode("utf-8", "replace")))
        sys.exit(2)
    return result.stdout.decode("utf-8", "replace").replace("\r\n", "\n")


def show(commit, path):
    result = subprocess.run(["git", "show", "%s:%s" % (commit, path)], stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    if result.returncode != 0:
        return None
    return result.stdout.decode("utf-8", "replace").replace("\r\n", "\n").split("\n")


def changed_files(base, tip):
    out = git("diff", "--name-only", "--diff-filter=AM", base, tip)
    return [f for f in out.split("\n") if f]


def norm(line):
    return " ".join(line.split())


def trivial(line):
    s = line.strip()
    return s == "" or s in ("}", ")", "{", "},", "),", "})", "})", "return", "return nil", "return true", "return false", "default:", "else {", "} else {") or s.startswith("//")


def main():
    args = [a for a in sys.argv[1:] if not a.startswith("-")]
    verbose = "-v" in sys.argv
    show_all = "--all" in sys.argv
    if len(args) not in (1, 2):
        sys.stderr.write(__doc__)
        sys.exit(2)
    old_fork = args[0]
    new_tree = args[1] if len(args) == 2 else "HEAD"
    old_base = git("merge-base", old_fork, "origin/main").strip()
    print("previous release %s sat on upstream %s; auditing %s" % (
        git("rev-parse", "--short", old_fork).strip(), git("rev-parse", "--short", old_base).strip(),
        git("rev-parse", "--short", new_tree).strip()))

    totals = collections.OrderedDict()
    skipped_catalogs = 0
    # A fork-only file has no upstream counterpart to merge into: it is either
    # still there, or gone whole, which no line comparison would show.
    gone_files = [f for f in git("diff", "--name-only", "--diff-filter=A", old_base, old_fork).split("\n")
                  if f and show(new_tree, f) is None]
    if gone_files:
        print("fork-only files of the previous release that %s no longer has:" % git("rev-parse", "--short", new_tree).strip())
        for f in gone_files:
            print("  " + f)
    for path in changed_files(old_base, old_fork):
        # The three catalogs are rebuilt from the text baseline after a sync
        # (TEXT-AGENT.md); their lines are values, compared by that tool.
        if path.replace("\\", "/") in CATALOGS:
            skipped_catalogs += 1
            continue
        base_lines = show(old_base, path)
        old_lines = show(old_fork, path)
        new_lines = show(new_tree, path)
        if old_lines is None or base_lines is None:
            continue
        base_set = set(norm(l) for l in base_lines)
        new_set = set() if new_lines is None else set(norm(l) for l in new_lines)
        pairs = set(zip([norm(l) for l in new_lines or []], [norm(l) for l in (new_lines or [])[1:]]))
        # fork-added: in the previous release, not in the upstream it sat on
        added = [i for i, l in enumerate(old_lines) if norm(l) not in base_set]
        added_set = set(added)
        # runs of fork-added lines the new tree lacks
        hunks = []
        run = []
        for i, line in enumerate(old_lines):
            lost = i in added_set and norm(line) not in new_set
            if lost:
                run.append(i)
            elif run:
                hunks.append(run)
                run = []
        if run:
            hunks.append(run)
        rows = []
        for run in hunks:
            before = next((j for j in range(run[0] - 1, -1, -1) if j not in added_set), None)
            after = next((j for j in range(run[-1] + 1, len(old_lines)) if j not in added_set), None)
            silent = (before is not None and after is not None and
                      (norm(old_lines[before]), norm(old_lines[after])) in pairs)
            code = [old_lines[i] for i in run if not trivial(old_lines[i]) and not old_lines[i].strip().startswith("//")]
            if not code and not verbose:
                continue
            rows.append((silent, run[0] + 1, run, code))
        if not rows:
            continue
        silent_rows = [r for r in rows if r[0]]
        ref_rows = [r for r in rows if not r[0]]
        if not show_all:
            rows = silent_rows
            if not rows:
                totals[path] = (0, len(ref_rows))
                continue
        totals[path] = (len(silent_rows), len(ref_rows))
        print("\n== %s  (%d silent, %d refactored)" % (path, len(silent_rows), len(ref_rows)))
        for silent, lineno, run, code in rows:
            tag = "silent" if silent else "refactored"
            print("  [%s] old line %d-%d: %d line(s) gone%s" % (
                tag, lineno, run[-1] + 1, len(run), "" if code else " (comments/blank only)"))
            for line in code:
                print("      - " + norm(line)[:150])
            if verbose:
                for i in run:
                    if trivial(old_lines[i]) or old_lines[i].strip().startswith("//"):
                        print("      ~ " + norm(old_lines[i])[:150])
                if silent:
                    b = max(j for j in range(run[0] - 1, -1, -1) if j not in added_set)
                    a = next(j for j in range(run[-1] + 1, len(old_lines)) if j not in added_set)
                    print("      context: ... %s  >>>HERE>>>  %s ..." % (norm(old_lines[b])[:60], norm(old_lines[a])[:60]))

    print("\n== summary (silent, refactored) — %d file(s) ==" % len(totals))
    for path, (s, r) in totals.items():
        print("  %3d %3d  %s" % (s, r, path))
    if not totals and not gone_files:
        print("  nothing lost: every fork-added line and fork-only file is still in the tree")
    if skipped_catalogs:
        print("  (%d i18n catalog(s) not audited here: check them with tools/text_baseline.sh)" % skipped_catalogs)


CATALOGS = ("internal/i18n/chinese.go", "internal/i18n/english.go", "internal/i18n/traditional.go")


if __name__ == "__main__":
    main()
