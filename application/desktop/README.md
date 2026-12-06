# nulo desktop · native shell

`ui/design/desktop/` 的 MyGo 原生实现，并接入仓库里的
`github.com/xiaokuang95/nulo/sdk`。目标是按最新 Codex App 的原生页面、视觉和交互 1:1 复刻，当前尚未完成，逐项差距与证据见 [CODEX_PARITY.md](CODEX_PARITY.md)。当前参考为 Windows Codex `26.1123.13983.0`，默认使用浅色中性色；保留 Moss 暗色主题及 nulo 的会话、审批和 Changes / Plan / Terminal 工作流。界面与对话、导航和设置由 MyGo 原生 UI 渲染；新建聊天右侧工作区使用不受信任的原生 WebView 打开 HTTP/HTTPS 页面。

## 运行

```sh
cd application/desktop
go tool mygo build
open dist/darwin-amd64/nulo.app
```

`go run .` 每次都会先编译 Go/MyGo 依赖，首次或改代码后会明显变慢；慢的是
编译，不是窗口本身。开发时也可以：

```sh
go build -o /tmp/nulo-dev .
/tmp/nulo-dev
```

工作区默认取 `git rev-parse --show-toplevel`，否则取当前目录；启动后会记住
最后一次打开的项目。需要覆盖时：

```sh
NULO_WORKSPACE=/path/to/repo /tmp/nulo-dev
```

`NULO_HOME`、`NULO_CODING_AGENT_DIR`、`NULO_SESSION_DIR` 沿用 SDK 的约定；
旧的 `NULO_CODING_AGENT_SESSION_DIR` 仍作为兼容项。模型和供应商读取
`~/.nulo/agent/models.json`；默认模型、思考等级读取
`~/.nulo/agent/settings.json`。

检查：

```sh
go test ./...
go tool mygo vet
```

测试里的模型服务器是本地 `httptest`，不会访问外网。截图回归仍使用
`model.go` 里的固定数据，不依赖 SDK：

```sh
NULO_SCREENSHOT=/tmp/nulo.png NULO_STATE=paper \
  go test -run TestNativeScreenshot
```

可用状态：`appearance`、`settings`、`paper`、`new`、`plan`、`terminal`、
`context`、`approved`、`model`、`palette`、`rename`、`attachments`、
`slash`、`mention`、`commit`、`rewind`、`collapsed`、`collapsedgroup`、`projecthover`、
`projectnew`、`mid`、`wide`、
`threshold`、`narrow`、`narrowdock`、`narrowside`、`compact`。

## SDK 接入

- **会话**：启动时用 `sdk.ListAllSessions` 恢复所有工作区的会话；切换到历史
  会话时用 `Runtime.ResumeSession` 懒加载，首次打开新项目时创建
  `AgentSessionServices`。
- **发送**：`Session.Prompt` 在后台执行，`Session.Subscribe` 的事件投影成
  thinking、正文、工具卡、审批卡、变更摘要和状态栏。图片附件编码成
  `sdk.ImageAttachment`，作为 image content block 随 prompt 发送。停止调用
  `Session.Abort`。
- **审批**：`SessionStartOptions.ApproveTool` 把工具调用交给桌面权限模式。
  Manual 对命令和文件写改等待 Allow once / Allow matching calls / Deny；
  Auto edits 直接放行文件写改，命令仍需审批；Auto 放行全部。Plan only 仅允许
  read/ls/grep/find/plan，其余工具直接返回错误，不弹出批准入口。匹配授权只适用于
  同一会话、目录、工具和参数，不能越过 Plan only。
- **Plan**：SDK 的 `plan` 工具调用 `Session.SetPlan`，以 custom entry 持久化
  并发出 `plan_update`；桌面端实时刷新右侧 Plan 面板，重启和 fork 后仍在。
  无效的 steps 参数会返回错误并保留已有计划；显式传入 `[]` 可以清空计划。
  如果 settings.json 显式配置了 `defaultTools`，需要把 `"plan"` 加进列表。
  Windows 原生验收见 `.tmp-shots/windows_plan_smoke.py`、
  `windows_permission_smoke.py` 和对应 `native-plan-current`、
  `native-permission-current` 的 `result.json`：覆盖实际工具请求、进度/清空、
  无效参数恢复、权限切换、命令/文件副作用、默认权限写入失败重试和重启保留。
- **供应商密钥**：设置页可以写入/清除 `auth.json` 里的 provider API key，
  文件权限为 0600；模型和密钥来源无需重启。每个供应商的 `Test` 会用首个
  模型发一个很小的探针请求，验证 key、endpoint 和模型是否连通，错误只
  显示脱敏后的响应文本。
- **供应商/模型配置**：Providers & models 提供 Add provider、Add model、
  Edit、Delete 表单；保存时重建 SDK services 校验，失败会恢复原文件。高级
  字段（headers、compat、cost、oauth、modelOverrides 等）可以在表单的
  Advanced JSON 中维护，也可以继续用 `models.json` 编辑器。
- **MCP 与插件状态**：Capabilities 显示每个 MCP server 是 Connected /
  Configured / Not connected / Off，并列出当前 session 加载的 native plugins
  和加载诊断。插件从 settings 的 extensions、用户 plugins 目录和可信项目的
  `.nulo/plugins` 加载；可以直接打开目录并 Reload。
- **MCP 配置**：Capabilities 可以 Add / Edit / Delete MCP 服务器，表单覆盖
  name、description、command、args、URL、env、headers、enabled，以及
  exposure、toolExposure、timeout、cwd 等额外字段的 Advanced JSON。Arguments
  支持 JSON 字符串数组，例如 `["C:\\Program Files\\MCP\\server.js", ""]`，可保留
  路径空格、引号、空参数及 Unicode；简单参数仍可用空格分隔。编辑已有配置时以
  JSON 数组显示，避免仅修改描述就改变启动参数。删除跨全局和项目两处配置时，
  任一步失败都会恢复已写入的文件，解除占用后可重试。
- **skills 管理**：Capabilities 可以新建 skill（名称、描述、正文）、用结构化
  表单编辑描述和正文（其他 frontmatter 原样保留）、打开 Raw `SKILL.md`
  编辑器、删除用户/项目 skill，以及启停。MCP 开关在可信项目
  `.nulo/mcp.json` 写入 `enabled` 覆盖；skills 开关写入
  `desktop-settings.json` 的 `disabledSkills`。两者都会重建 services，断开并
  重连 MCP。Global/Project `mcp.json` 和用户/项目 skills 文件夹可直接打开，
  Reload 会重新发现。插件或外部路径的 skill 只读。
- **上下文**：`Session.Messages`、模型的 `ContextWindow` 和最近一轮 usage
  生成用量条；`/compact` 调用 `Session.Compact`。
- **分支与消息操作**：fork 使用 `Runtime.Fork`，回退使用
  `Session.NavigateTree`。消息菜单支持复制、编辑并重发、重试回答、从该消息
  分支、删除该消息及后续内容；编辑/重试/删除都会在 JSONL 里保留旧分支。
- **Rewind**：会话菜单列出每个用户消息之前的 checkpoint，可跳到任意一个；
  线程回退用 `NavigateTree`，选中的位置单独追加到会话 JSONL；不再发送消息、立即
  关闭或强制结束后重启也会保留，旧分支仍在日志中。发送前会在 agent 目录保存该 checkpoint 的
  工作区变更快照（git 变更和未忽略的 untracked 文件，最多 16 MB / 256
  文件），回退时可选择恢复这些文件；HEAD 已经移动或工作区已经切换时拒绝
  恢复，避免把提交后的工作区写回旧状态。文件恢复失败时，对话框会说明线程已经
  回退及已恢复的文件数量，保留原检查点供重试；普通文件读取快照后用临时文件替换，
  快照缺失或替换失败时保留当前文件。
- **重命名/删除**：写回 SDK 的 session JSONL，不只是改内存；删除前要求确认。
- **变更审核**：每次写类工具结束后读取 `git status` / `git diff`；支持单文件
  Stage / Unstage / Revert、按 hunk 反向应用、打开本地编辑器、逐文件
  review note 和逐行 review note；Stage all、Commit 执行真实 git 命令。
  行内 note、文件 note 和 reviewed 状态在刷新 diff 时按路径保留。
- **项目信任**：项目默认不可信，项目级 MCP、skills、plugins 不加载。设置页
  或 Capabilities 可以信任/撤销；信任根按 git common dir 计算，worktree 与
  主仓库共享，保存在 `desktop-settings.json`，刷新服务时会重建会话引擎。
- **个性化指令**：Personalization 可编辑用户级 `AGENTS.md` / `AGENTS.override.md`；信任项目后还可编辑当前目录的同名文件。保存只影响新建会话，已有或恢复的聊天保留原指令。每个目录优先采用 `AGENTS.override.md`，即使它为空也会屏蔽同目录的 `AGENTS.md`；用户指令先于项目指令加载。指令读取遵循 SDK 的上下文策略，项目编辑入口的信任限制不影响指令读取。
- **会话导出**：Device storage 的 Export JSONL 使用原生保存对话框导出完整快照，保护源文件和已有目标；运行中、等待审批或还有暂停队列时拒绝导出，完成或移除待发消息后可重试。读取失败或 JSONL 损坏时保留源文件且不发布目标。
- **用量统计**：Usage 汇总当前会话投影分支中 SDK 记录的输入、输出、缓存和费用。切换聊天和重启保留各自数值；模型价格修改只影响后续请求，历史费用使用已保存的值。provider 未提供用量时，SDK 可能保留零值；这里不是账户账单。
- **桌面偏好**：默认权限、默认 thinking、时间戳、thinking 折叠状态、紧凑
  密度、完成通知和项目信任存在 `~/.nulo/agent/desktop-settings.json`
  （0600），下次启动继续生效。窗口失焦时，turn 完成、需要审批或失败会发
  系统通知；点击通知回到对应会话。主题、时间戳、thinking 折叠、密度和通知开关保存失败时保留原值并报告错误，排除文件占用后可从原控件重试。
- **终端**：右侧 Terminal 有 `Shell` 和 `Agent` 两个页签。Shell 是 MyGo
  terminal 插件的真实 pty（libghostty-vt，自绘终端），可直接输入、运行
  全屏程序、复制粘贴；Agent 页签保留 `bash` / `powershell` 工具的输出镜像。
  `mygo build` 会下载并打包对应平台的 libghostty-vt。
- **Worktree**：环境选择里的 Worktree 会执行 `git worktree add`，把当前会话
  切换到隔离目录并从 HEAD 创建 `nulo/wt-*` 分支；切换 Local 会回到仓库根目录。
  已有会话文件的会话会 resume 同一份 JSONL；尚未落盘的新会话会在目标 CWD
  新建 SDK session。worktree 从当前 HEAD 创建，未提交改动不会带过去；工具、
  终端和 Changes 都使用 worktree 的 CWD。环境菜单还提供 Merge into Local
  （要求本地工作树干净，使用 `--no-ff`）和 Remove worktree（确认后切回 Local，
  删除目录和分支）。合并冲突会打开冲突对话框：可以逐个打开文件，在内置
  三方视图里查看 base / local / worktree，编辑 Result 或整文件采用其中一侧，
  保存后自动 stage；也可以 Mark resolved、Refresh，最后 Complete merge 或
  Abort merge。映射保存在
  `~/.nulo/agent/desktop-worktrees.json`，重启后恢复；删除会话时会同时删除
  该会话的 worktree 和 `nulo/wt-*` 分支，确认框会明确提示。
- **附件**：文件选择器、拖拽或 composer 里的剪贴板图片（⌘V）都会随 prompt
  发送；图片按 image block 上传（单张上限 10 MB），以缩略图预览。点开大图后
  可裁剪、旋转 90°、水平/垂直翻转、自由画红线标注，Save image 生成新的图片
  文件并替换 composer 附件；其他文件以路径写入 prompt。

## 界面

- **Sidebar**：Codex 工作区标识、New chat、Scheduled、搜索、Plugins、Projects（打开/整理/添加），以及独立 Recents 会话列表；⌘O 打开项目。Scheduled 目前只展示明确的未支持状态，不执行或保存计划任务。
- **Workspace**：新聊天分栏显示构建提示与固定 composer、本机/项目上下文选择，以及原生浏览器新标签/URL 搜索/前进后退/刷新/展开与恢复构建面板/隐藏与恢复浏览器/打开终端；分栏与全视图共用同一组 Browser / Terminal 标签，终端进程与标签选择归属各自聊天，惰性创建的 WebView、地址草稿、导航历史和加载错误也各由所属聊天保存。切换聊天或布局保留页面 DOM；关闭标签或应用时释放对应原生页面；活动网页不跨应用重启恢复。浏览器全视图另提供 Chat 页签和底部浮动聊天输入框，可展开/收起、选模型与权限并发送；已加载网页以不受信任的 HTTP/HTTPS WebView 运行。普通会话内容显示在浅色圆角工作区，composer 固定于底部；Changes / Plan / Terminal / Context 作为可选的右侧抽屉。
- **Dock**：Changes / Plan / Terminal / Context，可拖拽调宽，窄窗口下变为抽屉。
  Plan 面板消费 SDK 的 `plan_update` 事件；尚无计划时显示空状态。
- **Overlays**：命令面板、设置、模型选择、权限选择、环境选择、slash 菜单、
  @ 文件菜单、重命名、删除确认、commit 对话框与 toast。

响应式断点和原型一致：窗口窄于 1180 时 dock 收为右侧抽屉，窄于 900 时
侧栏收为左侧抽屉。

## 可交互

- **审批**：Allow once / Always allow / Deny 决定真实工具是否执行，并同步会话
  状态、terminal、后续消息和 toast。
- **发送**：Enter 发送，Shift+Enter 换行；附件路径随用户消息展示。运行中的
  会话可以停止。
- **Slash**：输入 `/` 打开命令面板，支持过滤、上下选择、Tab 补全和 Esc 关闭。
  已实现 `/plan`、`/diff`、`/review`、`/terminal`、`/model`、`/settings`、
  `/context`、`/compact`、`/approve`、`/clear`。
- **@ 文件**：输入 `@` 扫描当前 workspace 的 git 跟踪文件和未忽略文件，按
  文件名/路径过滤并插入，支持键盘选择；索引缓存 5 秒，写文件或 stage/revert
  后立即失效。
- **会话**：新建、切换、全文搜索、筛选、fork、重命名、复制 ID、删除（带
  确认，并清理 worktree）、回退到任意 checkpoint；右侧 `…` 菜单和会话行
  右键都可以打开会话操作。
- **Changes**：逐文件 review note、逐行 review note、Mark all reviewed、
  Prev / Next、复制 patch、Open / Stage / Unstage / Revert file、逐 hunk
  revert、Stage all、Commit。
- **Context**：token 明细、已加载文件/skill、Compact。
- **模型 / 权限 / 环境**：composer 上的 chip 打开原生 popover，模型列表可
  按 provider / model 名搜索；设置里的模型选择会同时更新当前会话和默认模型。
  Providers & models 支持表单化增删改 provider/model；Capabilities 支持
  MCP/skills 的新增、编辑、删除和启停。
- **供应商 API key**：Providers & models 每个供应商有 Test、Set/Replace/Clear；
  弹窗里用密码输入框写入本地 auth.json，Test 异步显示 Testing / Connected /
  错误原因。
- **附件**：拖拽文件到 composer、点 paperclip 打开系统文件选择器，或直接粘贴
  剪贴板图片；图片会以 image block 发送，缩略图可点开查看大图、裁剪、旋转、
  翻转和自由标注。
- **设置**：按新版参考分为 App、Data & Privacy、Integrations、Coding；顶部搜索可按分类/名称和多词筛选。Notifications 独立管理通知，Archived chats 可恢复归档会话，Device storage 显示存储及导出；Configuration 保留 Agent 默认值/配置编辑，并提供 Providers & models、Usage 和 About 入口。General 内有 Permissions 与 General 分组，默认权限、thinking、时间戳与 thinking 折叠会写入偏好；Appearance 可切换 Neutral/Moss、紧凑密度并显示系统 reduced-motion 状态。Browser 入口可打开新的真实浏览器工作区而保留原聊天草稿。Voice、Mini & Pets、Computer use 当前明确提示未实现，不能视为已完成页面。显示偏好保存成功后即时生效，重启后保留。
  Capabilities 可以新增/编辑/删除 MCP 与 skills、开关启停、编辑
  `mcp.json` / `SKILL.md`、打开 skills / plugins 文件夹、查看 MCP 连接状态
  和插件诊断，并触发重新加载。
- **命令面板**：⌘K 搜索会话和动作，支持键盘执行。

Windows 原生验收：`.tmp-shots/windows_latest_welcome_smoke.py` 每次从当前源码构建专用 exe 并记录 SHA-256；`native-latest-welcome-current/result.json` 的九组检查覆盖新版分栏、真实发送、长模型名、工作树往返、880×620、草稿重启及真实 HTTP 前进/后退/刷新。浏览器收起/恢复用实际页面像素验证，并覆盖宽输入框控件、系统项目选择器取消、收起状态下 Ctrl+N 与两份草稿重启保留；`windows_latest_settings_smoke.py` 与 `native-latest-settings-current/result.json` 覆盖设置导航/搜索、通知和归档恢复的文件占用失败及原控件重试、新浏览器保留旧草稿、窄窗口抽屉与两次重启。全视图另由 `.tmp-shots/windows_browser_full_view_smoke.py` 从当前源码独立构建并验收；`native-browser-full-view-current/result.json` 记录最终二进制 SHA-256 `2690e0283366791ffb2cb3857b4aadc25ba4ae0581b0e37e765b3d042e40e51c`、22 组客户端/外框截图及 10 组检查结果。覆盖 1280×820 / 880×620 的实际全视图控件与布局、Chat/Browser 切换、浮动输入框收起重开、模型与权限选择、两次精确本地 provider 发送、退出及重启草稿恢复；新增最小窗口的真实文件选择器、附件增高/保留/移除，以及加载实际本地网页后的输入、发送、菜单、聊天气泡和退出对话。浮动菜单已按参考改为白色圆角，输入与附件/选项/发送同排。旧 880×620 截图实际为 Plan 抽屉的结论已撤销，旧结果保存在 `native-browser-full-view-superseded/`；新脚本检查控件、画布、地址框坐标和输入布局。根/desktop 全量测试、两处 `go vet`、desktop `go tool mygo vet`、Windows 构建与 `git diff --check` 均通过，日志见 `.tmp-shots/browser-full-view-final-*`。旧版本原生脚本保留历史证据；再次运行时需按最新导航更新坐标。

全视图 Terminal 另由 `.tmp-shots/windows_browser_terminal_smoke.py` 从当前源码构建并验收；`.tmp-shots/native-browser-terminal-current/result.json` 记录 SHA-256 `6d21af7ffbac8415f60ae83e786e12937036d198e7793c8145386f7fae0d5882`、5 组检查及 9 组客户端/外框截图。真实 PowerShell 标签替代空白浏览器标签，“+”显示相邻浏览器标签；选中与关闭按钮分开，标签宽度随窗口缩小。1280×820 / 880×620 原生验收确认所有标签选择、关闭、“+”与退出控件位于窗口内且可操作；打开终端、从 Browser/Chat 返回及关闭浏览器后均可直接输入，无需再点击终端。通过 PowerShell 内存变量、实际进程 PID 和精确的五行文件结果验证切换保留同一 shell，关闭终端标签后进程实际退出，聊天独立草稿保持。Provider 请求数为 0。最新 Codex 空白会话的安全页眉截图 `codex-ui-reference-current/29-terminal-after-new-tab-click-header.png` 确认“+”保留现有终端并新增浏览器标签。Root/desktop 全量测试、两处 `go vet`、`go tool mygo vet`、Windows build 与 `git diff --check` 七项通过，见 `.tmp-shots/browser-terminal-final-validation-status.json`；独立验证构建与原生验收二进制 SHA-256 一致。较早的五张宽窗口截图存于 `native-browser-terminal-before-focus-layout/`，不作为窄窗口或自动焦点的验收证据。本轮仅覆盖全视图中的一个终端和一个浏览器标签；后续分栏及聊天隔离的验收见下文，任意数量标签、标签重启恢复及终端内容逐像素一致性仍未完成。

分栏与全视图统一标签的后续验收见 `.tmp-shots/windows_browser_tabs_smoke.py`、`native-browser-tabs-current/result.json`：最终二进制 SHA-256 `44709f6da09422a29bee697ed6be05833f4cc7f2ca406770b435493879841934`，9 组检查、17 组客户端/外框截图通过。分栏 Open Terminal 直接显示终端，展开/退出、Browser 切换和隐藏/恢复保留实际 PowerShell 变量与 PID；终端打开时可在聊天输入并缩放，焦点与草稿保持。1280×820 / 880×620 的标签和窗口操作均可达。Ctrl+N 不继承终端，两份聊天启动不同 PID，Alt 历史恢复各自标签、变量与草稿；全视图 Chat 选择也归属各自聊天，返回后可立即输入。宽侧栏与窄抽屉的 Terminal 都返回已有工作区 shell，原生子进程检查确认只有一份 shell；关闭其中一个仅结束其自身 shell，关闭最后终端恢复空白浏览器，旧面板不会再次启动隐藏进程。干净重启保留两份草稿且不启动已关闭 shell。新建和 fork 的运行时标签从空状态开始。原生检查未发 provider 请求。Root/desktop 全量测试、两处 vet、mygo vet、Windows build 和 diff 检查七项通过，见 `browser-tabs-final-validation-status.json`，独立构建与原生验收 SHA 一致。目前每份聊天仅有一个终端及一个浏览器标签；任意数量标签、活动网页跨重启恢复和完整视觉对照仍是缺口，整体 1:1 未完成。
Windows 原生 per-chat WebView 验收见 `.tmp-shots/windows_browser_pages_smoke.py`、`.tmp-shots/native-browser-pages-current/result.json`：本轮从源码构建的 SHA-256 `2b0be3069393e2deab3d33b71d514d004b938de5a89ae1324628ed37481d8b8c`；7 组检查和 13 组客户端/外框配对截图通过。两个聊天分别加载真实 localhost 文档，以页面 token、JavaScript 计数器、滚动值和 HTTP history 验证 DOM、滚动与前进/后退彼此独立且聊天切换不重载；全视图 Chat/Browser 切换、880×620 缩放、展开/退出、侧栏隐藏/恢复保留页面；延迟导航在非活动聊天完成不覆盖活动页；关闭页后 heartbeat 停止，重开为新 history；本地连接拒绝错误可见，同一地址栏可原地重试；关闭应用后所有页面定时器停止，重启保留聊天草稿但不重建活动网页或发送浏览器请求。原生验收 provider 请求为 0。`browser-pages-final-validation-status.json` 记录 root/desktop 全量 tests、两处 vet、MyGo vet、Windows 独立构建及 diff check 七项通过，独立构建哈希与原生 exe 一致。完整 DOM/history 重启恢复、每聊天多标签和完整视觉对照仍未实现，整体 Codex 1:1 未完成。

## 快捷键

| Windows / Linux | macOS | 行为 |
|---|---|---|
| `Ctrl+K` | `⌘K` | 命令面板 |
| `Ctrl+N` | `⌘N` | 新会话并聚焦输入框 |
| `Ctrl+O` | `⌘O` | 打开项目目录 |
| `Ctrl+B` | `⌘B` | 侧栏 |
| `Ctrl+J` | `⌘J` | 右侧 dock |
| `Ctrl+,` | `⌘,` | 设置 |
| `Ctrl+F` | `⌘F` | 聚焦会话搜索 |
| `Ctrl+Shift+D` | `⇧⌘D` | 打开 Changes |
| `Ctrl+Shift+P` | `⇧⌘P` | 打开 Plan |
| `Alt+←` / `Alt+→` | `Alt+←` / `Alt+→` | 后退 / 前进 |
| `Shift+Tab` | `Shift+Tab` | 循环权限模式 |
| `Esc` | `Esc` | 优先关闭弹层或抽屉，没有打开的弹层时停止运行中的会话 |

快捷键提示随平台显示；Windows / Linux 的命令面板、slash 菜单、设置和按钮提示
使用 Ctrl。关闭搜索或命令面板后新建会话，可以直接输入，不需要再点 composer。
Windows 原生验收见 `.tmp-shots/windows_keyboard_smoke.py` 与
`.tmp-shots/native-keyboard-current/result.json`：真实按键、前进/后退、最小窗口、
抽屉与停止操作，以及多个独立草稿的重启恢复均有断言和截图。

## 文件

```text
application/desktop/
├── main.go          # MyGo window 入口
├── host.go          # SDK host、项目/服务索引、会话创建/恢复
├── host_events.go   # SDK 事件投影、plan、usage、terminal
├── host_actions.go  # 模型/thinking、compact、fork、rewind、消息操作、rename、delete
├── checkpoints.go   # rewind 的工作区文件快照
├── host_media.go    # 图片附件读取、MIME 与大小检查
├── app.go           # 应用状态、发送、审批、会话操作、命令面板
├── view.go          # 三栏布局、titlebar、sidebar、窄屏抽屉
├── thread.go        # 消息、工具卡、审批卡、变更摘要
├── message_actions.go # 消息复制/编辑/重试/删除/分支菜单
├── rewind.go        # checkpoint 列表与恢复对话框
├── composer.go      # composer、slash、@、附件、popover
├── dock.go          # Changes / Plan / Terminal / Context
├── diff_comments.go # 逐行 review note
├── terminal_dock.go # 真实 pty shell、Shell/Agent 页签
├── browser_page.go # 按聊天惰性创建和释放 native WebView
├── browser_tabs.go # 分栏/全视图标签与选择状态
├── browser_workspace.go # 新聊天分栏浏览器/终端工作区
├── browser_full_view.go # 浏览器全视图与浮动 Chat
├── worktree.go      # worktree 创建/切换、状态持久化
├── git.go           # git status/diff、单文件/hunk 操作、stage、commit
├── preferences.go   # 桌面偏好、项目信任、disabled skills、thinking/权限默认值
├── notifications.go # turn 完成/审批/失败的系统通知
├── config_editor.go # models.json / mcp.json / SKILL.md 编辑器与保存回滚
├── config_json.go   # JSON 配置读写、Advanced JSON 合并和 KEY=VALUE 解析
├── mcp_config.go    # MCP 列表、项目 enabled 覆盖、启停重载
├── mcp_form.go      # MCP 新增/编辑/删除表单
├── skill_form.go    # skill 新建/编辑/删除与路径保护
├── skill_edit.go    # skill 描述/正文结构化编辑与 frontmatter 保留
├── provider_form.go # provider/model 新增/编辑/删除表单
├── merge_conflict.go # worktree 合并冲突列表与三方合并编辑器
├── skills_config.go # skills 列表、禁用集合、启停重载
├── file_index.go    # workspace 文件扫描与 @ 过滤缓存
├── image_preview.go # 图片缩略图、剪贴板粘贴、裁剪、旋转/翻转与标注
├── overlays.go      # 命令面板、设置、重命名、删除确认、commit
├── model.go         # 数据结构和截图 fixture
├── theme.go         # Neutral / Moss tokens
├── widgets.go       # 通用按钮、chip、进度条、checkbox
├── icons.go         # 代码绘制的 SVG 图标
├── host_test.go     # 真实 SDK host 的流式/审批/恢复/fork/回退测试
├── preferences_test.go # 桌面偏好与项目信任测试
├── config_editor_test.go # 配置编辑与失败回滚测试
├── config_json_test.go # Advanced JSON 合并与校验测试
├── mcp_config_test.go # MCP 项目覆盖测试
├── mcp_form_test.go # MCP 表单增删改测试
├── skills_config_test.go # skills 启停与持久化测试
├── skill_form_test.go # skill 新建/编辑/删除测试
├── provider_form_test.go # provider/model 表单测试
├── file_index_test.go # workspace 文件索引测试
├── image_preview_test.go # 剪贴板图片粘贴、裁剪、旋转与标注测试
├── git_actions_test.go # 单文件/hunk 审核、stage/unstage 测试
├── diff_comments_test.go # 逐行 review note 测试
├── checkpoints_test.go # checkpoint 快照/恢复测试
├── skill_edit_test.go  # 结构化 skill 编辑测试
├── merge_conflict_test.go # 二进制与 rename/delete 合并冲突测试
├── worktree_test.go # worktree 创建/切换/合并冲突/重启恢复测试
├── git_test.go      # git 变更读取测试
└── visual_test.go   # 无头截图回归（fixture）
```

## 边界

主应用已经是真实 SDK host：会启动运行时、执行工具、读写会话 JSONL、读取
git 变更并持久化项目选择。截图回归和 `newFixtureApp` 仍刻意使用内存 fixture，
只用于稳定的视觉对比。

仍保留的边界：rewind 的文件快照只覆盖 checkpoint 时记录过的变更文件，不会
删除之后新建的未跟踪文件；HEAD 移动后需要手动处理。二进制、删除和
rename/delete 冲突可以在内置三方视图中整侧采用；rename/rename 冲突需要
手动决定保留哪个路径，仍建议用外部编辑器处理。
