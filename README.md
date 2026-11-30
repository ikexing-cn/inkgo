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
| [cmd/inkgo](cmd/inkgo/main.go) | 装配应用、窗口生命周期、系统对话框和窗口回调 |
| [desk](desk/doc.go) | 界面、导航、用户操作与后台结果的协调；包内文件分工见入口注释 |
| [desk/book](desk/book/book.go) | 界面线程看到的书内容、版本与写后刷新 |
| [ext](ext/host.go)、[ext/hostapi](ext/hostapi/api.go) | 扩展宿主：装配、依赖、开关、宿主开的点；`hostapi` 是宿主和扩展之间的契约 |
| `ext/<id>` | 各扩展，按 [cmd/inkgo/modules.go](cmd/inkgo/modules.go) 中的注册顺序装配。对外的接口在 `ext/<id>/<id>api`，自己的文案在 `ext/<id>/<id>text` |
| 写作：focus、goal、names、find、notes | 专注、目标、名字补全、全书查找、批注 |
| 设定和大纲：[lore](ext/lore/module.go)、[outline](ext/outline/doc.go)、[hooks](ext/hooks/module.go) | 设定、章纲与卷纲、伏笔 |
| AI：[talk](ext/talk/module.go)、continue、draft、[propose](ext/propose/module.go)、[check](ext/check/module.go)、usage | 讨论、续写、起草、改稿建议、检查、用量记录 |
| 文件：snaps、trash、cats、[backup](ext/backup/module.go)、[export](ext/export/module.go)、[phone](ext/phone/doc.go) | 快照、废纸篓、作品分类、备份、导出、手机预览 |
| 基础：[context](ext/context/module.go)、[marks](ext/marks/module.go)、[ai](ext/ai/module.go) | 资料库（别的扩展往里登记章纲、设定等）、正文标记和页边批注、模型服务和 AI 契约 [aiapi](ext/ai/aiapi/api.go) |
| [desk/kit](desk/kit/doc.go) | 调色板、尺寸和共用界面零件 |
| [editor](editor/editor.go) | 文本编辑、撤销、光标、标记与排版；不依赖作品或 AI 实现 |
| [workspace](workspace/store.go) | 作品类型与规则、文件读写、校验和外部修改保护 |
| [ai](ai/ai.go)、[writing](writing/writer.go)、[talkbook](talkbook/book.go) | 模型服务、模型句柄和笔；续写与正文检查的请求；讨论工具读写的书中文档 |
| [inference](inference/model.go)、[prompt](prompt/prompt.go)、[model](model/client.go) | 共用推理规则、上下文预算、模型配置及网络协议 |
| [shelf](shelf/shelf.go)、[prefs](prefs/prefs.go)、[locales](locales) | 作品库与本机设置、每本作品的界面偏好、界面上共用的文案 |
| [internal](internal)、[tokens](tokens/tokens.go) | 有具体用途的小工具、测试辅助和 token 估算 |

主要依赖方向：入口装配 `desk`、扩展宿主和各扩展。`desk` 只经 `hostapi` 用扩展，例外（`aiapi`、`contextapi`、`loreapi` 的几处）列在 [ext/boundary_test.go](ext/boundary_test.go)，限到具体文件。扩展之间只经声明过的依赖、用对方的 `<id>api`。AI 的功能都经 `aiapi` 用模型，`ai` 组合 `writing` 和 `model`。界面和 AI 都使用 `workspace`，底层不反向依赖界面。对应边界由各包的依赖测试保护。

## 架构演进方向

当前代码正按分阶段方案就地收拢架构（详见 [0001-modular-architecture.md](docs/decisions/0001-modular-architecture.md)）：

- **Core + 4 个粗粒度编译期模块**：保留纯文本写作内核（编辑器、专注、查找、废纸篓、分类、基础导出），外围功能收拢为 `story`（设定/大纲/伏笔/起名/批注）、`ai`（模型服务/讨论/续写/起草/改稿建议/检查/用量）、`backup`（快照/自动备份）与 `extras`（手机预览/字数目标）四个内置模块，以显式强类型 Go 接口替代 `ext.Host` 反射与字符串扩展点。
- **演进路线**：Phase 0（基建、`LF` 规范与轻量 ADR）→ Phase 1（本机配置与作品目录严格拆分）→ Phase 2（`editor/` 四个领域无关通用原语）→ Phase 3（拆分 `desk.App` 并落地 Core + 4 模块）→ Phase 4（清理旧宿主壳）。

## 从一个操作读起

- **启动和换书**：[main](cmd/inkgo/main.go) → `desk.New/Open/attach`（[app.go](desk/app.go)）→ `workspace.Open`。
- **打字和保存**：[editor](editor/editor.go) → [save.go](desk/save.go) 的停笔保存 → [opened.go](desk/opened.go) 的当前章与冲突状态 → `Book.SaveChapterOver` → [workspace/prose.go](workspace/prose.go) 的写前版本比对。
- **外部改稿检查**：[main](cmd/inkgo/main.go) 的窗口活动通知 → [save.go](desk/save.go) 的前台轮询 → `Book.PollChapter` → [workspace/tree.go](workspace/tree.go) 同次读取树和当前章时间戳。后台暂停周期检查，返回立即检查；自动保存照常。
- **讨论和 AI 提议**：[talkrun.go](ext/talk/talkrun.go) 的 `Send/Say` → `Panel.Talk` 经 `aiapi` 取模型 → [ext/talk/engine](ext/talk/engine/engine.go)。流式结果交回所属讨论轮次；提议经 `aiapi.Proposals` 交给改稿建议，工具 `propose_edit` 在 [ext/propose/tool.go](ext/propose/tool.go)，采纳、拒绝在 [view.go](ext/propose/view.go)。

阅读状态时区分三处：Store 是磁盘上的作品；Book 是界面线程最近读到的书内容；`openChapter` 是编辑器里尚未保存的字和外部冲突。后台任务使用 Store，交回界面后刷新 Book；集合访问的借用规则写在 Book 的类型注释中。

## 规范和设计依据

- [AGENTS.md](AGENTS.md)：开发流程、验证要求与 ADR 纪律。
- [DESIGN.md](DESIGN.md)：界面规范与唯一事实来源（配合 `desk/kit` token 与 Go 截图测试；`prototype/` 仅作历史参考，不再作为强制镜像维护，也不纳入 `npm run verify`）。
- [docs/decisions/](docs/decisions)：核心架构与硬约束 ADR（模块化演进 [0001-modular-architecture.md](docs/decisions/0001-modular-architecture.md)、编辑器原语 [0002-editor-primitives.md](docs/decisions/0002-editor-primitives.md)、配置与存储 [0003-config-and-storage.md](docs/decisions/0003-config-and-storage.md)、文件存储与轮询 [0004-file-storage-and-polling.md](docs/decisions/0004-file-storage-and-polling.md) 等）。
- [docs/ideas.md](docs/ideas.md)：待评估的产品构想池。
- [.agents/skills](.agents/skills)：按任务启用的工作方法，不必为普通代码修改通读所有技能。
