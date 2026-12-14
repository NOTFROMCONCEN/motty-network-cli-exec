#!/usr/bin/env bash
P="$1"; UP=origin/main; FK=backup/pre-rebase-20261204-0901; BASE=2de1449b
git show "$UP:$P" > /tmp/tt_up.go 2>/dev/null
git show "$BASE:$P" > /tmp/tt_base.go 2>/dev/null
git show "$FK:$P" > /tmp/tt_fork.go 2>/dev/null
cp /tmp/tt_up.go "$P"
git merge-file -L upstream -L base -L fork "$P" /tmp/tt_base.go /tmp/tt_fork.go
