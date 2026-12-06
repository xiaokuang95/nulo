# Codex App desktop — UI 设计原型

本目录是 nulo 的 Codex App 1:1 UI 设计工作区。**整体设计尚未完成验收**，目前只推进这里的 HTML / CSS / JavaScript。先完成页面、交互状态和最新版参考对照，再进入 `application/desktop` / SDK 实现。既有 Go/SDK 工作区修改保留。

参考基线是 Windows Codex App **26.1123.13983.0**。页面、证据与未完成项见 [DESIGN_PARITY.md](DESIGN_PARITY.md)。原型可点击、检查通过或截图平均差异较小，都不能代替完整 1:1 验收。

## 打开原型

无构建步骤，无第三方包，无外部资源请求。直接打开 `index.html`，或运行：

```sh
python -m http.server 8765 --directory ui/design/desktop
# http://127.0.0.1:8765/
```

主要参考尺寸为 **1280×820**；Computer use / Browser 顶部参考使用 **1280×600**。同时检查 1440、1728、880、620、390px 宽度的布局健壮性；更窄视口不表示原版有手机端。

| 入口 | 设计内容 |
| --- | --- |
| `/` | 新聊天：340px 主侧栏、320px 构建栏和浏览器工作区 |
| `/?setup=windows` | 参考中的 Windows setup 卡；Continue 只给本地预览反馈 |
| `/#/chat/s1` | 示例消息、审批、工具、变更；正文仍待原版参考 |
| `/#/settings/general` | 独立 340px 设置导航，18 个一级页面 |
| `/#/scheduled` | 参考中的空态、680px 创建弹窗、Advanced |
| `/#/plugins` | 插件市场、搜索、Add 菜单、Slack 详情 |
| `/?plugins=loading#/plugins` | 明确的本地加载状态；`error` 为错误状态 |

Settings 的 Coding 顺序为 Hooks → Code Review → Git → Environments → Worktrees。Provider / Skills & MCP / Usage / About 保留在 Configuration 二级，属于 nulo 扩展。

## 已加入设计的界面与交互

- 新聊天、浏览器分栏/全视图/隐藏恢复、浮动 Chat、标签与终端。首次发送会继承新聊天工作区，切换聊天保留各自草稿、标签、地址、历史和终端显示。
- Settings General、Notifications、Voice、Keyboard shortcuts 的当前参考正文；权限依赖、快捷键搜索/编辑/冲突/撤销、Customize 展开，以及 General Send message 与通知下拉菜单等本地交互。
- Appearance 的颜色模式、主题/字体菜单、Advanced；Mini & Pets 的九种宠物；Computer use 与 Browser 的当前不可用状态和设置分组。
- Scheduled 空态与创建弹窗、Plugins 市场及 Slack 详情。创建后的任务详情、删除确认、插件安装及数据管理弹窗仍是候选设计。
- 菜单支持方向键、Home/End、Esc、Tab 和外部点击；模态弹窗阻止背景导航。620px 窗口可通过标题栏打开浏览器全视图。

没有最新版正文参考的页面仍是候选稿，具体缺口列在设计对照清单中。

## 原型边界

数据来自合成 fixture，不读取个人 Codex 的认证、配置或聊天。浏览器地址只改变本地预览，Terminal 不启动 shell，任务不实际调度，插件不安装或连接服务，设置不修改系统、录音或控制电脑。附件只保留在浏览器内存。外观偏好使用 `localStorage` 的 `nulo.desktop.prototype.v1`；示例数据刷新重置。

常用快捷键：Ctrl+N 新聊天，Ctrl+F 搜索，Ctrl+B 侧栏，Ctrl+K 命令面板，Ctrl+, 设置，Alt+左/右页面历史，Enter 发送、Shift+Enter 换行，Esc 先关闭当前弹层。

## 设计验证

```sh
node ui/design/desktop/compare.cjs --self-test
node ui/design/desktop/smoke.cjs --screenshots .tmp-shots/design-codex-current
node ui/design/desktop/compare.cjs
```

当前检查覆盖 **292 项交互，146 张截图，93 组同尺寸参考对照**。它们是设计证据，不是整体 1:1 通过结论。

`smoke.cjs` 使用临时 Edge/Chrome profile 和 loopback 静态服务，冻结全部源码及 PNG 素材。`result.json` 记录实际 SHA-256、截图裁剪和弹窗位置、运行错误、外部请求、缺失素材；运行中修改源码会失败。每次截图也检查 SVG 引用是否存在。

`compare.cjs` 输出参考在左、原型在右的对照图、差异图和 `comparisons/comparison.json`。检查缺失文件、尺寸与截图哈希，不缩放图片、不设置相似度通过门槛。`compared_not_accepted` 表示产物已生成，视觉仍须人工核对。可用 `--mapping file.json` 添加或覆盖配对，格式见脚本注释。

## 文件职责

| 文件 | 职责 |
| --- | --- |
| `index.html` / `app.css` / `data.js` | 外壳、基础组件、SVG、合成 fixture |
| `app.js` | 路由、聊天/项目/设置、模块事件与焦点管理 |
| `workspace.js` / `codex.css` | 浏览器/终端、分栏、全视图与浮动 Chat |
| `codex-settings.css` | 独立设置导航和正文容器 |
| `settings-core.js` / `.css` | General、Notifications、Voice、Keyboard shortcuts |
| `settings-extra.js` / `.css` | Appearance、Mini & Pets、Computer use、Browser |
| `destinations.js` / `.css` | Scheduled、独立及 Settings 中的插件市场 |
| `assets/` | 本地宠物、颜色模式与集成图标 PNG |
| `smoke.cjs` / `compare.cjs` | 原型交互验证、截图和参考对照 |
