# AGENTS.md

Inkgo（暂定名）是一个写作软件：纯 Go（`CGO_ENABLED=0`），UI 基于 `github.com/egoist/mygo`。编辑器在 `editor/`，可执行入口在 `cmd/inkgo/`。

模块分工和关键调用链见 [README.md](README.md)。

## 提交前

```sh
npm run verify
```

一分钟左右（测试要重跑时近两分钟），都绿才算完成。编排写在 `scripts/verify.ts` 开头，包含 `verify-ui`、`go test`、4 路分片 `desk` 测试、`frame timing` 与 `verify-design`，各项也能单独跑。要留意的几项：

- `npm run verify-ui`：先跑 `go vet ./...`，检查主程序与扩展 i18n 文案及 `locales/catalog_gen.go` 是否最新，再跑工具包检查 `mygo vet`（查界面代码有没有把一帧里的东西 `*ui.Context`、`ui.Element` 留到帧外；后台任务要叫界面重画，用起头那一帧取的 `c.Services()`）。
- `go test` 与 4 路 `desk` 测试覆盖各包单元与无头界面测试；`frame timing` 随后单独执行帧耗时测试。
- `npm run verify-design` 要联网，只在 `DESIGN.md` 改了还没提交时自动跑；`npm run verify -- --design` 强制跑。

`scripts/` 里的 TypeScript 由 Node 直接运行（Node ≥ 22.18），不装 tsx 或任何 npm 依赖。所有文本文件统一使用 LF 行尾（由 `.gitattributes` 约束），修改 `DESIGN.md` 与 `docs/` 时尤其注意保持 LF。

界面改动渲染截图核对：`SHOT=<目录> go test ./cmd/inkgo` 截整个窗口的几处布局，`SHOT=<目录> go test ./desk -run Shot` 截界面的各个状态。Go 测试里的 `SHOT` 都是目录，每个测试往里写自己命名的图。

要一本有内容的书来试功能：`go run ./cmd/sample <目录>` 写出两本测试用的书（各 15 章，带设定、卷、章纲、伏笔，正文里故意埋了和设定对不上的地方，清单在 `cmd/sample/books/` 各文件开头），再用 `go run ./cmd/inkgo -work <目录>/<书名>` 打开。

## 界面：以 DESIGN.md 与截图测试为准

动界面之前按需读 `DESIGN.md`，不要整篇读：先 `grep -n '^#' DESIGN.md` 看目录，只读 `Overview` 里「怎么维护」和这次改动碰到的小节（按钮、菜单、对话框等）。

`DESIGN.md`、`desk/kit`（`tokens.css` / `theme.go`）与 Go 无头/截图测试（`SHOT=`）共同构成界面的唯一事实来源；`prototype/` 仅作历史参考，不再作为强制 1:1 镜像维护。

1. 界面规则、色值、尺寸与交互以 `DESIGN.md` 和 Go 界面/截图测试为准；作者提了一条不只管一处的要求（「按钮应该统一右对齐」这种），照 `DESIGN.md` 的「怎么维护」写进去，与代码同一次提交。
2. 改了主程序 `locales/` 或模块 `modules/<id>/<id>text/` 文案后，模块侧跑 `npm run ext-locales`，主程序按 `verify-ui` 提示更新 `locales/catalog_gen.go`。
3. 换界面的方向、给界面做视觉评审，照 `.agents/skills/oil-ui/SKILL.md` 的做法；它和 `DESIGN.md` 说的不一样时，以 `DESIGN.md` 为准。

## 架构决策记录（docs/decisions/）

- 仅在涉及**顶层架构、落盘/配置格式、跨模块契约或非显而易见的硬约束**时，才在 `docs/decisions/` 中记录或更新 ADR。
- 日常功能开发、样式调整或局部修补**不要**新建 ADR。
- 同一主题演进时优先**就地更新**已有 ADR，保持总数精简（约 8–15 份）。
- 固定三段结构：`## 背景与约束`、`## 决定与不变量`、`## 放弃的方案与原因`；保持 LF 行尾，无自定义校验脚本。
- 尚未落地的产品想法归入 `docs/ideas.md`，不混入决策记录。
