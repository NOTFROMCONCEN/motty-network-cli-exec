#!/usr/bin/env bash
set -e
REPO="$(cd "$(dirname "$0")/.." && pwd)"
cd "$REPO"
TMP="$REPO/build/wb_test"
mkdir -p "$TMP"

export PATH="/f/A_Projects_pack_Classified/01_网络运维工具/NetSpec Motty/.tools/go/bin:$PATH"
export GOPROXY="https://goproxy.cn,direct"
export GOROOT="F:\A_Projects_pack_Classified\01_网络运维工具\NetSpec Motty\.tools\go"

# 4 chunks by first letter AFTER "Test" prefix
CHUNKS=("Test[A-F]" "Test[G-M]" "Test[N-S]" "Test[T-Z]")
N=${#CHUNKS[@]}

echo "=== compiling test binary ==="
go test ./internal/workbench -count=1 --run='^$' 2>&1 | tail -1

echo "=== launching $N parallel chunks ==="
PIDS=()
START=$(date +%s)
for i in $(seq 0 $((N-1))); do
  PAT="${CHUNKS[$i]}"
  go test ./internal/workbench -count=1 -timeout 40m -run "$PAT" -v > "$TMP/wb_par_$i.log" 2>&1 &
  PIDS+=($!)
  echo "  chunk $i ($PAT)"
done

FAIL=0
for pid in "${PIDS[@]}"; do
  wait "$pid" || FAIL=1
done
END=$(date +%s)
echo "=== done in $((END - START))s ==="

TOTAL_FAIL=0
for i in $(seq 0 $((N-1))); do
  CF=$(grep -c -- '--- FAIL' "$TMP/wb_par_$i.log") || CF=0
  CP=$(grep -c -- '--- PASS' "$TMP/wb_par_$i.log") || CP=0
  echo "  chunk $i: $CP pass, $CF fail"
  TOTAL_FAIL=$((TOTAL_FAIL + CF))
done
echo "=== total failures: $TOTAL_FAIL ==="
if [ "$TOTAL_FAIL" -gt 0 ]; then
  for i in $(seq 0 $((N-1))); do
    grep -- '--- FAIL' "$TMP/wb_par_$i.log"
  done | sort -u | head -30
fi
