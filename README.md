# Inkgo

写长篇小说的桌面软件，支持正文编辑、章纲与故事大纲、设定、讨论和 AI 辅助写作。产品用纯 Go 编写（`CGO_ENABLED=0`），原生界面基于 mygo。

## 运行

Go 版本见 [go.mod](go.mod)。验证脚本需要 Node ≥ 22.18，无须安装 npm 依赖。

```sh
go run ./cmd/inkgo
go run ./cmd/inkgo -work <作品目录>
```

`go run ./cmd/sample <目录>` 可以生成两本有内容的测试作品。

```sh
npm run verify
```

`npm run verify` 并发执行 `verify-ui`（`go vet`、`mygo vet` 与 i18n 校验）、`go test`、4 路分片的 `desk` 界面测试、`frame timing` 帧耗时测试，并在 `DESIGN.md` 变更（或传入 `--design`）时运行 `verify-design`。全套验证和截图用法见 [AGENTS.md](AGENTS.md)，各检查的编排在 [scripts/verify.ts](scripts/verify.ts)。

## 代码地图

| 位置 | 职责 |
| --- | --- |
| [cmd/inkgo](cmd/inkgo/main.go) | 装配应用（[modules.go](cmd/inkgo/modules.go)）、窗口生命周期、系统对话框和窗口回调 |
| [desk](desk/doc.go) | 核心界面（`Shell`、`WorkSession`、`Settings`）、专注写作、查找替换、废纸篓、分类、基础导出与模块宿主协调 |
| [desk/book](desk/book/book.go) | 界面线程看到的书内容、版本与写后刷新 |
| [modules](modules/module.go) | 模块契约与注册表（[registry.go](modules/registry.go)、[host.go](modules/host.go)）：强类型 Go 接口、生命周期、开关与异常隔离 |
| [modules/story](modules/story/module.go) | 故事模块：设定（[lore](modules/story/lore/panel.go)）、大纲与章纲（[outline](modules/story/outline/doc.go)）、伏笔（[hooks](modules/story/hooks/panel.go)）、人名补全与页边批注 |
| [modules/ai](modules/ai/module.go) | AI 模块：服务商配置、讨论（[talk](modules/ai/talk/panel.go)）、续写、起草、改稿建议（[propose](modules/ai/propose/propose.go)）、检查（[check](modules/ai/check/panel.go)）、用量与模型底层包（`engine`、`writing`、`talkbook`、`inference`、`prompt`、`model`、`tokens`） |
| [modules/backup](modules/backup/module.go) | 备份模块：章节快照与自动压缩备份 |
| [modules/extras](modules/extras/module.go) | 辅助模块：[手机预览](modules/extras/phone.go)与字数目标 |
| [desk/kit](desk/kit/doc.go) | 调色板、尺寸和共用界面零件 |
| [editor](editor/editor.go) | 文本编辑、撤销、光标、标记与排版及 4 项通用原语；不依赖作品或 AI 实现 |
| [workspace](workspace/store.go) | 作品类型与规则、文件读写、校验和外部修改保护 |
| [shelf](shelf/shelf.go)、[prefs](prefs/prefs.go)、[locales](locales) | 作品库与本机设置、每本作品的界面偏好、界面上共用的文案 |
| [internal](internal) | 原子写入、测试截图、i18n/源码检查与辅助工具 |

主要依赖方向：`cmd/inkgo` 显式装配 `desk` 与 `story`、`ai`、`backup`、`extras` 四个编译期模块；`desk` 仅依赖 `modules` 契约接口（不直接导入具体模块实现）；`modules/story` 与 `modules/ai` 互不直接导入，仅经 `modules.StoryAPI` / `modules.AIAPI` 协作；`editor` 与 `workspace` 不反向依赖界面或模块。各层边界由 [desk/imports_test.go](desk/imports_test.go) 与 [modules/boundary_test.go](modules/boundary_test.go) 保护。

## 架构说明

代码采用 **Core + 4 个粗粒度编译期模块** 结构（详见 [0001-modular-architecture.md](docs/decisions/0001-modular-architecture.md)）：

- **Core（写作核心）**：在 `desk/` 与 `editor/` 中承载纯文本写作主干（正文编辑器与 4 项领域无关原语、专注写作、全书查找替换、废纸篓、作品分类管理与基础导出），并将宿主的窗口外壳（`Shell`）、作品会话（`WorkSession`）与设置（`Settings`）拆分为独立协调对象。
- **4 个编译期内置模块**：`story`、`ai`、`backup`、`extras` 在 [cmd/inkgo/modules.go](cmd/inkgo/modules.go) 中显式装配，通过 `modules` 强类型 Go 接口与 Core 协作。

## 从一个操作读起

- **启动和换书**：[main](cmd/inkgo/main.go) → `desk.New/Open/attach`（[app.go](desk/app.go)）→ `workspace.Open`。
- **打字和保存**：[editor](editor/editor.go) → [save.go](desk/save.go) 的停笔保存 → [opened.go](desk/opened.go) 的当前章与冲突状态 → `Book.SaveChapterOver` → [workspace/prose.go](workspace/prose.go) 的写前版本比对。
- **外部改稿检查**：[main](cmd/inkgo/main.go) 的窗口活动通知 → [save.go](desk/save.go) 的前台轮询 → `Book.PollChapter` → [workspace/tree.go](workspace/tree.go) 同次读取树和当前章时间戳。后台暂停周期检查，返回立即检查；自动保存照常。
- **讨论和 AI 提议**：[talkrun.go](modules/ai/talk/talkrun.go) 的 `Send/Say` → `Panel.Talk` 经 `ai/backend` 取模型 → [modules/ai/engine](modules/ai/engine/engine.go)。流式结果交回所属讨论轮次；提议经 `propose` 交给改稿建议，工具 `propose_edit` 在 [modules/ai/propose/tool.go](modules/ai/propose/tool.go)，采纳、拒绝在 [view.go](modules/ai/propose/view.go)。

阅读状态时区分三处：Store 是磁盘上的作品；Book 是界面线程最近读到的书内容；`openChapter` 是编辑器里尚未保存的字和外部冲突。后台任务使用 Store，交回界面后刷新 Book；集合访问的借用规则写在 Book 的类型注释中。

## 规范和设计依据

- [AGENTS.md](AGENTS.md)：开发流程、验证要求与 ADR 纪律。
- [DESIGN.md](DESIGN.md)：界面规范与唯一事实来源（配合 `desk/kit` token 与 Go 截图测试；`prototype/` 仅作历史参考，不再作为强制镜像维护，也不纳入 `npm run verify`）。
- [docs/decisions/](docs/decisions)：核心架构与硬约束 ADR（模块化演进 [0001-modular-architecture.md](docs/decisions/0001-modular-architecture.md)、编辑器原语 [0002-editor-primitives.md](docs/decisions/0002-editor-primitives.md)、配置与存储 [0003-config-and-storage.md](docs/decisions/0003-config-and-storage.md)、文件存储与轮询 [0004-file-storage-and-polling.md](docs/decisions/0004-file-storage-and-polling.md) 等）。
- [docs/ideas.md](docs/ideas.md)：待评估的产品构想池。
- [.agents/skills](.agents/skills)：按任务启用的工作方法，不必为普通代码修改通读所有技能。
