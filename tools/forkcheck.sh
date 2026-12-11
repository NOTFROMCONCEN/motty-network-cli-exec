#!/usr/bin/env bash
# forkcheck.sh — fork 同步/发版前的测试判决器
#
# 把「跑套件 → 收集 --- FAIL → 与已知清单比对 → 只报差集」自动化，
# 替代手工 grep 完整日志 + 逐条对照手册 §5 表的流程。
#
# 用法（repo/ 下，先设手册 §0 的 Go 环境变量）:
#   bash tools/forkcheck.sh                    # 快速模式: wb 并行分片 + 已知失败 -skip
#   bash tools/forkcheck.sh --full             # 发版前全量: 不 skip(仍分片), 判决仍对照清单
#   bash tools/forkcheck.sh --shards 1         # 内存紧张时退回串行(2 路 ≈ 22GB 峰值)
#   bash tools/forkcheck.sh --update-known     # 把清单外失败追加进已知清单(人工复核后)
#
# 判决语义与手册 §5 一致: 「清单外」的失败才是回归; 清单内失败视为 Windows 环境固有。
# 已知清单: tools/known-failures-windows.txt (每行 ^Name$|^Name/ 锚定正则, # 开头为注释)
#
# 原理: workbench 是单包巨套件(6000+ 测试、包内串行), 用上游官方 tools/testslice
# 按哈希分片, 各片作为独立进程**同时**跑(上游 CI 同款做法)。
#
# 覆盖完整性: 每一次 go test 都必须在日志里留下 ok/FAIL 结论行; 结论行少于
# 调用次数(编译失败、命令行过长、超时截断)就报「覆盖不完整」并以 2 退出——
# 2026-12-11 实测过两类静默丢测试: 照抄上游 Linux 的 -max-pattern 120000 在
# Windows 32KiB 命令行上限下整批不跑; 套件撞 -timeout 被 panic 截断。
#
# (同功能的 PowerShell 版两次死于 pwsh 原生命令的 StandardOutputEncoding
#  怪癖, 测试执行一律走 bash。)
set -u
cd "$(dirname "$0")/.."
KNOWN=tools/known-failures-windows.txt
FULL=0; SHARDS=2; UPDATE=0
while [ $# -gt 0 ]; do
  case "$1" in
    --full) FULL=1 ;;
    --shards) SHARDS="$2"; shift ;;
    --update-known) UPDATE=1 ;;
    *) echo "未知参数: $1 (支持 --full/--shards N/--update-known)"; exit 2 ;;
  esac
  shift
done
case "$SHARDS" in ''|*[!0-9]*|0) echo "--shards 必须是正整数"; exit 2 ;; esac

LOGDIR="${FORKCHECK_LOGDIR:-${TMPDIR:-/tmp}/forkcheck}"
mkdir -p "$LOGDIR" && rm -f "$LOGDIR"/*.log "$LOGDIR"/*.count 2>/dev/null
STAMP="$(date '+%F %T')"
T0=$(date +%s)
W() { echo "$(cygpath -w "$1" 2>/dev/null || echo "$1")"; }

SKIP=$(grep -vE '^(#|$)' "$KNOWN" 2>/dev/null | tr '\n' '|' | sed 's/|$//')
[ "$FULL" = 1 ] && SKIP=""

# ── 1) 非 workbench 套件 ─────────────────────────────────────────
echo "== [1/2] 非 workbench 套件 =="
mapfile -t PKGS < <(go list ./... 2>/dev/null | grep -vE 'internal/workbench$')
LOG1="$LOGDIR/nonwb.log"
if [ -z "$SKIP" ]; then
  go test "${PKGS[@]}" -count=1 >"$LOG1" 2>&1 < /dev/null
else
  go test "${PKGS[@]}" -count=1 -skip "$SKIP" >"$LOG1" 2>&1 < /dev/null
fi
C1=$?
# 结论行: 每个包一行 ok/FAIL, 外加「无测试文件」的包
N1=$(grep -cE '^(ok|FAIL|\?)\s' "$LOG1")
echo "  exit=$C1  结论行=$N1/${#PKGS[@]}  用时=$(( $(date +%s) - T0 ))s  log=$(W "$LOG1")"
BAD1=0; [ "$N1" -lt "${#PKGS[@]}" ] && BAD1=1

# ── 2) workbench 套件(并行分片) ──────────────────────────────────
echo "== [2/2] workbench 套件 ($SHARDS 路并行, full=$FULL) =="
T1=$(date +%s)
run_shard() {   # $1 = 分片序号; 在后台子 shell 里跑
  local i=$1 pat n=0 log="$LOGDIR/wb_shard_$1.log"
  : > "$log"
  while IFS= read -r pat; do
    [ -z "$pat" ] && continue
    n=$((n + 1))
    if [ -z "$SKIP" ]; then
      go test ./internal/workbench -count=1 -timeout 20m -run "$pat" >>"$log" 2>&1 < /dev/null
    else
      go test ./internal/workbench -count=1 -timeout 20m -run "$pat" -skip "$SKIP" >>"$log" 2>&1 < /dev/null
    fi
    [ $? -ne 0 ] && echo "  分片 $((i + 1)) 第 $n 批有失败(继续跑完收集全量清单)"
  done < <(go run ./tools/testslice -n "$SHARDS" -i "$i" -max-pattern 12000 ./internal/workbench 2>"$log")
  echo "$n" > "$LOGDIR/wb_shard_$1.count"
}
for ((i = 0; i < SHARDS; i++)); do run_shard "$i" & done
wait

BATCHES=0; RESULTS=0; BAD2=0
for ((i = 0; i < SHARDS; i++)); do
  n=$(cat "$LOGDIR/wb_shard_$i.count" 2>/dev/null || echo 0)
  r=$(grep -cE '^(ok|FAIL)\s+motty/internal/workbench' "$LOGDIR/wb_shard_$i.log")
  BATCHES=$((BATCHES + n)); RESULTS=$((RESULTS + r))
  echo "  分片 $((i + 1))/$SHARDS: 批次=$n 结论行=$r 用时=$(( $(date +%s) - T1 ))s  log=$(W "$LOGDIR/wb_shard_$i.log")"
done
[ "$RESULTS" -lt "$BATCHES" ] || [ "$BATCHES" -eq 0 ] && BAD2=1
# 包级超时 panic 也算截断
grep -lE 'panic: test timed out' "$LOGDIR"/wb_shard_*.log >/dev/null 2>&1 && BAD2=1
echo "  wb 合计用时=$(( $(date +%s) - T1 ))s, 全程=$(( $(date +%s) - T0 ))s"

# ── 3) 判决: 提取 --- FAIL, 与已知清单比对, 只报差集 ──
K1=$(W "$KNOWN"); LOGDIR_W=$(W "$LOGDIR")
K1="$K1" LOGDIR_W="$LOGDIR_W" UPDATE_F="$UPDATE" STAMP_F="$STAMP" BAD1="$BAD1" BAD2="$BAD2" \
python - <<'PY'
import glob, io, os, re, sys

def failures(text):
    return [m.group(1) for l in text.split("\n") for m in [re.match(r"\s*--- FAIL:\s*(\S+)", l)] if m]

try:
    known = [l.strip() for l in io.open(os.environ["K1"], encoding="utf-8")
             if l.strip() and not l.strip().startswith("#")]
except OSError:
    known = []

logs = [os.environ["LOGDIR_W"] + "\\nonwb.log"] + sorted(glob.glob(os.environ["LOGDIR_W"] + "\\wb_shard_*.log"))
text = ""
for path in logs:
    try:
        text += io.open(path, encoding="utf-8", errors="replace").read() + "\n"
    except OSError:
        pass
fails = sorted(set(failures(text)))
new = [f for f in fails if not any(re.search(k, f) for k in known)]

print()
print("判决 @ %s: 失败 %d 个, 清单内 %d 个, 清单外(疑似回归) %d 个" % (
    os.environ["STAMP_F"], len(fails), len(fails) - len(new), len(new)))
if new:
    print("== 清单外失败(需逐个定性, 纯上游同命令复跑对照) ==")
    for f in new:
        print("  " + f)
    if os.environ["UPDATE_F"] == "1":
        with io.open(os.environ["K1"], "a", encoding="utf-8", newline="\n") as fh:
            fh.write("\n# %s 由 forkcheck --update-known 追加\n" % os.environ["STAMP_F"])
            for f in new:
                fh.write("^%s$|^%s/\n" % (f, f))
        print("已追加 %s —— 逐条人工复核后再信" % os.environ["K1"])

bad = os.environ["BAD1"] != "0" or os.environ["BAD2"] != "0"
if bad:
    print("覆盖不完整: 有 go test 没留下结论行(编译失败/命令行过长/超时截断), "
          "上面的失败清单不全——先看日志再下结论")
if new:
    sys.exit(1)
if bad:
    sys.exit(2)
print("干净: 覆盖完整, 全部失败都在已知清单内")
PY
