# TEXT-AGENT.md — 文案专项 Agent 约束

> 本文件是文案优化 Agent 的约束与操作手册。所有 fork 界面文案的修改必须遵循本文件。
> 同步上游时的文案保护机制也在这里定义。

---

## 项目结构

文案存放在 `internal/i18n/` 下的三个目录文件中：

| 文件 | 语言 | 条目数 |
|---|---|---|
| `chinese.go` | 简体中文 | ~3500 |
| `english.go` | 英文 | ~3500 |
| `traditional.go` | 繁体中文 | ~3900 |

每个文件包含多个 `var xxxXxx = XxxMessages{...}` 结构体字面量，按功能域分组
（如 `chineseTools = ToolsMessages{...}`、`chineseAIPanel = AIPanelMessages{...}` 等）。

结构体声明分布在同名功能文件中（如 `tools.go` 声明 `ToolsMessages`、
`ai_panel.go` 声明 `AIPanelMessages`）。

`fork.go` 是 fork 独有的文案文件，包含 `ForkMessages` 结构体，
**新增 fork 文案必须放在这里**，不要散布到上游文件。

---

## 文案质量标准

### 简洁
- 每条文案一个明确目的，删除冗余修饰词
- 按钮文案 ≤ 6 字，菜单项 ≤ 8 字，提示信息 ≤ 40 字
- 不重复上下文已隐含的信息（如"点击此按钮来..."→ 直接说动作）

### 准确
- 术语与实际功能一致，不用模糊的"相关"、"相应"
- 网络运维术语遵循行业惯例（如 VLAN、ACL、SNMP 不翻译）
- 占位符 `%s`、`%d`、`%[1]s` 等必须保留原位和原义

### 语气
- 面向网络运维工程师，专业但不生硬
- 用陈述句，不用命令式的"请"、"务必"
- 错误信息说明原因和下一步，不只说"失败了"

### 三语一致
- `chinese.go`、`english.go`、`traditional.go` 三语的**同一键**必须同步修改
- 繁体不只是简体的字形转换——用语习惯也要转换（如"信息"→"資訊"、"网络"→"網路"）
- `internal/i18n/traditional.go` 有守卫测试检查简体字混入

---

## 可修改与不可修改的键

### fork 独有键（完全控制）
这些键只存在于 fork，上游没有对应键。**可以自由修改值和措辞**：
- `Fork` 结构体下的全部键（`fork.go` 文件）
- `Tools.HighlightMaster`、`Tools.HighlightBuiltin`、`Tools.HighlightCustom` 族
- `Tools.BatchAdd*` 族
- `Tools.LabelHighlighting*` 族
- `Tools.SerialBaud*`、`Tools.ExecMode*`、`Tools.CLITimeout*` 族
- `AIPanel.ToolDeviceFacts`、`ToolInterfaceStatus`、`ToolConfigDiff`、`ToolGroupRun`、`Ops*` 族
- `Messages.SettingsJumpMode*`、`SettingsJumpHost*` 族
- `Messages.SettingsIntranetMode*` 族
- `Messages.HTTPFile`、`Messages.NavHTTPFile` 族（→ `HTTPFileMessages`）
- `savedState` 上的 `StatusBarOn`、`CompactDensity`、`CutoverGuardOff`、`ToolbarRailFold` 相关文案

### 上游共享键（合并感知）
这些键在 origin/main 也存在。修改值是允许的，但需要**记录到基线**（见下方保护机制），
否则下次同步上游时会被 origin/main 的原始值覆盖：
- 所有在 origin/main 的 `internal/i18n/` 中也存在的键
- 修改时必须保持占位符（`%s`、`%d` 等）的数量和顺序不变

### 不可修改
- 占位符的类型和顺序（`%s` 不能改成 `%d`）
- 键名（`key:` 前面部分）
- 结构体归属（键所属的 `var` 字面量）

---

## 基线保护机制

### 创建基线

文案优化完成后，运行：
```bash
bash tools/text_baseline.sh snapshot
```
这会将当前三目录的全部键值对快照到 `internal/i18n/.text_baseline/` 目录。

### 同步上游后的恢复

上游同步的 i18n 目录重建流程（`final_catalogs` 系列）以 origin/main 为底，
会用上游原始值覆盖已被文案 Agent 优化过的值。同步完成后运行：
```bash
bash tools/text_baseline.sh restore
```
这会将基线中记录的优化值写回目录文件，**只覆盖基线中有记录的键**。
上游新增的键不受影响。

### 更新基线

文案 Agent 每次修改后（或 `restore` 后），重新快照：
```bash
bash tools/text_baseline.sh snapshot
```

### 判定优化是否被覆盖

```bash
bash tools/text_baseline.sh check
```
输出当前值与基线不一致的键列表。非空输出意味着同步覆盖了优化文案。

---

## 与上游同步的关系

上游同步（rebase + i18n 目录重建）按以下顺序处理文案：

1. **rebase 完成** → 目录文件此时是上游版 + fork 键（可能丢失部分 fork 键）
2. **结构体归属重建** → 按 struct membership 贴回 fork 键的值
3. **⬅ 基线恢复** → `text_baseline.sh restore` 把文案 Agent 的优化值写回
4. **编译器循环清尾** → 清理语法错误
5. **i18n 测试** → 确认三语完整、无简繁混入

**第 3 步是文案保护的关键**，不可跳过。如果跳过，所有优化文案会被上游原始值覆盖。

### fork 键丢失的判定与恢复

如果同步后 `grep -c "LabelHighlightingOn:" internal/i18n/chinese.go` 返回 0，
说明 fork 键被上游的 clean merge 静默冲掉了。恢复方法：

1. 从 `backup/pre-rebase-*` 分支取备份目录文件
2. 按 struct membership（见上方"可修改的键"列表）贴回 fork 键
3. 贴回后运行基线 `restore`

---

## 文件清单（文案 Agent 需要知道的）

| 文件 | 用途 | 是否可编辑 |
|---|---|---|
| `internal/i18n/chinese.go` | 简体中文目录 | ✅ 值可改，键不可 |
| `internal/i18n/english.go` | 英文目录 | ✅ 值可改，键不可 |
| `internal/i18n/traditional.go` | 繁体中文目录 | ✅ 值可改，键不可 |
| `internal/i18n/fork.go` | fork 独有文案结构体+值 | ✅ 可新增字段 |
| `internal/i18n/.text_baseline/` | 优化基线快照 | 脚本自动维护 |
| `internal/i18n/i18n.go` | Messages 总结构体 + 加载器 | ⚠️ 仅加接线行 |
| `internal/i18n/*_test.go` | 守卫测试 | ❌ 不可编辑 |
| 其他 `internal/i18n/*.go` | 上游功能域结构体声明 | ⚠️ 仅加字段（fork 键需对应） |

---

## 守卫测试

以下测试必须始终通过，否则 i18n 有问题：

| 测试 | 检查内容 |
|---|---|
| `TestEveryLanguageFillsEveryMessage` | 三语每个字段都有非空值 |
| `TestTraditionalCatalogHasNoSimplifiedCharacters` | 繁体目录无简体字混入 |
| `TestAISettingsCatalogIsCompleteInBothLanguages` | AI 设置双语完整 |

运行：`go test ./internal/i18n -count=1`

---

## 上游同步时的文案冲突处理

当 rebase 后 i18n 目录文件有冲突标记时：

1. **一律取上游侧**（`git checkout --ours` 或 `--ours`）
2. **不取 fork 侧**——fork 的增量由 rebase 后的重建统一贴回
3. 重建顺序：结构体文件先（fork 备份为底 + 上游净 diff 锚点插入），目录文件后（origin/main 为底 + fork 键按结构体归属贴回）
4. 最后运行 `text_baseline.sh restore`

这样做的原因：fork 的 i18n 增量是可以从备份完整重建的，
而上游的增量无法从 fork 侧恢复——所以冲突时保上游、后贴 fork。
