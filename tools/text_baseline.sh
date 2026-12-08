#!/usr/bin/env bash
# text_baseline.sh — 文案基线的快照/恢复/比对
# 用法: bash tools/text_baseline.sh snapshot|restore|check
set -e
REPO="$(cd "$(dirname "$0")/.." && pwd)"
cd "$REPO"
BASELINE_DIR="internal/i18n/.text_baseline"
CATALOGS=("chinese.go" "english.go" "traditional.go")
TAB=$(printf '\t')

action="$1"

# extract all key:full_value pairs from a Go i18n catalog
# values are normalized: surrounding quotes stripped, trailing commas stripped
extract() {
  local file="$1"
  python3 - "$file" <<'PY'
import io, re, sys, json
TAB = "\t"
src = io.open(sys.argv[1], encoding="utf-8").read()
result = {}
for mm in re.finditer(r"^var (\w+) = (\w+)\{", src, re.M):
    varname, stype = mm.group(1), mm.group(2)
    start = mm.end()
    close_m = re.compile(r"^\}", re.M).search(src, start)
    close_pos = close_m.start() if close_m else len(src)
    region = src[start:close_pos]
    for lm in re.finditer(r"^" + TAB + r"(\w+):\s*(.+?)(?:,\s*)?$", region, re.M):
        key = lm.group(1)
        raw = lm.group(2).strip()
        # strip surrounding quotes
        if raw.startswith('"') and raw.endswith('"'):
            raw = raw[1:-1]
        # unique identifier: StructName.Key
        result[stype + "." + key] = raw
print(json.dumps(result, ensure_ascii=False, sort_keys=True))
PY
}

# apply a value map to a Go i18n catalog (replace values for matching keys)
apply() {
  local file="$1" baseline="$2"
  python3 - "$file" "$baseline" <<'PY'
import io, re, sys, json
TAB = "\t"
src_path = sys.argv[1]
baseline = json.load(io.open(sys.argv[2], encoding="utf-8"))
src = io.open(src_path, encoding="utf-8").read()
changed = 0
# group baseline keys by struct type for batch processing
by_struct = {}
for full_key, val in baseline.items():
    stype, key = full_key.split(".", 1)
    by_struct.setdefault(stype, {})[key] = val
for stype, kv in by_struct.items():
    var_match = re.search(r"^var (\w+) = " + re.escape(stype) + r"\{", src, re.M)
    if not var_match:
        continue
    var_start = var_match.end()
    close_m = re.compile(r"^\}", re.M).search(src, var_start)
    close_pos = close_m.start() if close_m else len(src)
    region = src[var_start:close_pos]
    new_region_lines = []
    region_changed = False
    for line in region.split("\n"):
        km = re.match(r"^(" + TAB + r"(\w+):\s*)(.+?)(\s*,?\s*)$", line)
        if km and km.group(2) in kv:
            new_val = kv[km.group(2)]
            old_val = km.group(3).strip()
            if old_val.startswith('"') and old_val.endswith('"'):
                old_val = old_val[1:-1]
            if old_val != new_val:
                new_line = km.group(1) + '"' + new_val + '",'
                new_region_lines.append(new_line)
                region_changed = True
                changed += 1
                continue
        new_region_lines.append(line)
    if region_changed:
        src = src[:var_start] + "\n".join(new_region_lines) + src[close_pos:]
io.open(src_path, "w", encoding="utf-8", newline="").write(src)
print(f"  changed {changed} values")
PY
}

# compare current values against baseline
compare() {
  local file="$1" baseline="$2" lang="$3"
  python3 - "$file" "$baseline" "$lang" <<'PY'
import io, re, sys, json
TAB = "\t"
src = io.open(sys.argv[1], encoding="utf-8").read()
baseline = json.load(io.open(sys.argv[2], encoding="utf-8"))
lang = sys.argv[3]
diffs = 0
by_struct = {}
for full_key, val in baseline.items():
    stype, key = full_key.split(".", 1)
    by_struct.setdefault(stype, {})[key] = val
for stype, kv in by_struct.items():
    var_match = re.search(r"^var (\w+) = " + re.escape(stype) + r"\{", src, re.M)
    if not var_match:
        continue
    var_start = var_match.end()
    close_m = re.compile(r"^\}", re.M).search(src, var_start)
    close_pos = close_m.start() if close_m else len(src)
    region = src[var_start:close_pos]
    for key, optimized_val in kv.items():
        km = re.search(r"^" + TAB + re.escape(key) + r':\s*"(.*?)"\s*,?\s*$', region, re.M)
        if not km:
            continue
        current = km.group(1)
        if current != optimized_val:
            print(f"  OVERWRITTEN {lang}.{stype}.{key}")
            diffs += 1
print(f"  {lang}: {diffs} diffs out of {len(kv)} baseline entries")
if diffs > 0:
    sys.exit(1)
PY
}

case "$action" in
snapshot)
  mkdir -p "$BASELINE_DIR"
  for f in "${CATALOGS[@]}"; do
    lang="${f%.go}"
    echo "  snapshotting $lang..."
    extract "internal/i18n/$f" > "$BASELINE_DIR/$lang.json"
  done
  echo "baseline saved to $BASELINE_DIR/"
  ;;
restore)
  if [ ! -d "$BASELINE_DIR" ]; then
    echo "no baseline — run snapshot first"; exit 1
  fi
  for f in "${CATALOGS[@]}"; do
    lang="${f%.go}"
    echo "  restoring $lang..."
    apply "internal/i18n/$f" "$BASELINE_DIR/$lang.json"
  done
  echo "restore complete"
  ;;
check)
  if [ ! -d "$BASELINE_DIR" ]; then
    echo "no baseline — run snapshot first"; exit 0
  fi
  echo "checking..."
  FAILED=0
  for f in "${CATALOGS[@]}"; do
    lang="${f%.go}"
    compare "internal/i18n/$f" "$BASELINE_DIR/$lang.json" "$lang" || FAILED=1
  done
  if [ "$FAILED" -gt 0 ]; then
    echo "run 'text_baseline.sh restore' to fix"
    exit 1
  fi
  echo "all optimizations intact"
  ;;
*)
  echo "usage: bash tools/text_baseline.sh snapshot|restore|check"
  exit 1
  ;;
esac
