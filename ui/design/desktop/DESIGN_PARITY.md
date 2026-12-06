# Codex App 1:1 — UI 设计对照清单

## 完成门槛

先完成 `ui/design/desktop` 的最新版页面与状态设计，再进入 Go / SDK / 原生实现。**整体状态：未完成。** 本文不沿用原生功能测试的完成结论。

页面验收需要对应版本、状态与裁剪范围的参考，同尺寸核对布局、字体、间距、颜色、图标、文字、控件和弹层，并核对键鼠操作、焦点、历史与输入保留。默认、展开、选中、空态、错误、加载及返回路径缺少参考时，继续列为未确认。候选设计和 nulo 扩展不计入原版完成项。

## 版本与参考来源

2026-12-06 的系统 Name / Version 查询确认参考版本为 **OpenAI.Codex 26.1123.13983.0**。已有安全 UI 截图保存在 `.tmp-shots/codex-ui-reference-current/`。本轮验证只读取这些截图，不读取个人认证、配置、已有聊天或应用 archive。

- `01`–`29`：主导航、新聊天、浏览器、全视图、浮动 Chat、Terminal 页眉。主画面多为 x=300 或 x=340 的裁剪，不能据此证明整窗一致。
- `30`–`53`、`55`、`63`–`68`：当前设置导航与公开设置正文/菜单，包括 General、Appearance、Notifications、Voice、Mini & Pets、Keyboard shortcuts、Computer use、Browser。`80`/`81` 为通知菜单，`82` 为 General 的 Send message 菜单。
- `54` / `56` / `58` / `59`：Scheduled 空态、创建弹窗和 Advanced。
- `57` / `60` / `61` / `62`：插件市场、Slack 详情、Add 菜单和目录下半部分。
- `04-plugins-latest-main.png` 实际是欢迎页，不能作插件参考。带 `nulo` 的图片是实现侧画面。26.616.10790.0 的旧图不作最新版验收依据。
- `69`–`77`：快捷键当前版全文、各分类顶部/底部/中段切片、Customize 展开、编辑与选择器菜单；`78`–`82` 为插件与设置菜单补充。
- 名称不足以证明状态。例如 `41-settings-appearance-advanced-lower-current.png` 实际是 Advanced 收起页；`64-settings-codex-themes-current.png` 只显示 Theme 菜单，没有证明 Codex themes 后续页面。

## 已有参考与设计覆盖

下表的“已重建/已检查”均不表示逐像素验收通过。

| 页面/状态 | 当前参考 | 已重建与检查 | 剩余差异或证据缺口 |
| --- | --- | --- | --- |
| 主外壳 / 导航 | `01-sidebar-top`、`03-home-nav-top`、`03-home-latest-left` | 340px 侧栏、Codex、搜索、New chat、Scheduled、Plugins、Projects、Recents | 完整侧栏/账户/项目菜单，图标和字形细节 |
| 新聊天 / Windows setup | `01-empty-latest-main`、`06` | 320px 构建栏、浏览器、composer；环境相关 setup 变体 | 标志轮廓、窗口控件、模型/项目文字；Continue 后续缺参考 |
| 浏览器隐藏/恢复 | `07`–`12` | 宽 composer、标题栏恢复入口；保留工作区状态 | 原版所有入口的精确间距与已发送聊天状态 |
| 全视图 / 浮动 Chat | `13`–`25` | 同一 composer 移入浮层、收起、Chat breadcrumb、四行选项、Esc/键盘 | 菜单图标、模型/权限/环境子菜单、附件原版状态 |
| Terminal / 标签 | `28`、`29` | 替换空白页；“+”保留终端并新建浏览器；首次发送继承工作区 | 原版终端正文、拖动/排序、多标签溢出 |
| 地址/历史/错误 | 仅基础地址入口 | 本地 HTTP/HTTPS 预览、失败重输、Back 清除错误 | 原版实际网页、加载、错误/重试界面 |
| Settings 导航 | `02`、`30`、`51` | 独立 340px 导航、18 个一级页；搜索、返回、历史；Coding 顺序已更新 | `02` 只截前 300px；各条目图标仍有差异 |
| General | `32`、`37`、`39`、`40`、`82` | Permissions、General、Composer；Full access 依赖、目录本地编辑、Queue/Steer、Send message 三选一菜单 | 原版目录选择器；路径以合成值代替，字体与原生控件外观仍有差异 |
| Appearance | `31`、`38`、`42`、`46`、`48` 等 | System/Light/Dark、颜色/主题/字体、Advanced、字体样式/大小、分隔线、滑条；Theme/Font 菜单 | 原版颜色选择器、Codex themes 后续；字体菜单只覆盖可见列表，渲染/图标/细微间距仍有差异 |
| Notifications | `33`、`80`、`81` | 五行正文及开关；通知时机三选一和声音菜单（含 Choose custom sound） | 系统权限/通知投递状态；自定义声音文件选择器无参考且不打开 |
| Voice | `34` | Dictation unavailable 及说明，不显示假录音控件 | 可用/权限/录音状态无参考 |
| Mini & Pets | `35`、`52`、`55` | 九种宠物、选择、下部 Custom pets / Appearance / Pet size；本地 Wake Mini | Create/Wake/错误的原版状态；截图素材只证明静态样貌 |
| Keyboard shortcuts | `36`、`69`–`77` | 搜索、分类、各分类完整行与中段切片、Customize 展开、录制/编辑/冲突/删除撤销、选择器菜单 | 原版编辑/冲突弹窗；多键行垂直对齐与字体/字形细节 |
| Computer use | `49` | 单个不可用 Google Chrome 行，关闭且禁用 | 可用/设置/权限/运行状态无参考 |
| Browser | `50`、`63`、`68` | 不可用集成；General、Autofill、Extensions、Downloads、Browser permissions | Import/清理/历史/密码等管理弹窗仍是候选；不访问个人数据 |
| Scheduled | `54`、`58`、`59` | 空态、680×425 默认弹窗、Advanced；输入/取消/Esc/背景点击、校验、焦点 | 时区/模型以本地 fixture 文本展示；创建后的详情/运行、编辑/暂停/删除确认缺原版参考 |
| Plugins | `57`、`61`、`62` | 两列目录、搜索、Public、Add 菜单、禁用 Create；目录下半部与固定页头 | 品牌图标/字形仍有差异；Data & Analytics 中间内容、Development 标题、Productivity 条目未完整出现 |
| Slack 详情 | `60` | breadcrumb、安装入口、MCP、Information、版本 0.1.7 | banner 为近似图案；安装/账号连接、MCP 设置及其他详情缺参考 |

## 尚缺参考的完整页面/流程

以下仍是候选稿，整体 1:1 验收停在这些缺口：

- 聊天正文：用户/助手/思考/工具/审批/变更/计划卡片，运行/停止/失败/重试，附件、消息菜单与 diff 操作。
- Search 完整结果与筛选/空态；Projects 创建/排序/上下文菜单的完整流程。
- Settings Configuration、Personalization、Archived chats、Device storage；Coding 的 Hooks、Code Review、Git、Environments、Worktrees 正文及弹层。
- Scheduled 已创建任务、运行记录、错误/恢复；Plugins 的 Skills、安装/管理/连接、marketplace 弹窗及非 Slack 详情。
- 原版所有模型/权限/环境/项目菜单，以及设置中仍列为候选的二级流程。

需要对应版本、状态、尺寸的脱敏 UI 参考。含个人配置、指令、归档或聊天的区域应先遮蔽或使用空白/合成数据；不能以读取私人应用数据的方式补齐。Provider / Skills & MCP / Usage / About 是 nulo 的 Configuration 二级扩展，独立于原版对照。

## 可重复验证与实际证据

```sh
node ui/design/desktop/compare.cjs --self-test
node ui/design/desktop/smoke.cjs --screenshots .tmp-shots/design-codex-current
node ui/design/desktop/compare.cjs
```

当前证据为 **292 项设计交互检查、146 张截图、93 组同尺寸对照**。无浏览器运行错误、外部请求或缺失素材；30 个源码/素材文件的哈希在运行期间保持一致。所有截图时的 SVG 引用均能解析。

检查包括：菜单键盘与焦点；通知及 Send message 菜单的选项、Tab/Esc/外部点击；模态弹窗阻止背景历史/新聊天/命令面板；弹窗连续取消重开；首次发送保留全视图/标签/地址/终端；按聊天保留状态；地址错误后 Back；任务创建/校验/编辑/暂停/确认删除；插件本地安装取消/添加/移除；设置依赖/快捷键冲突；停止/重试计时器；620px 浏览器入口与窄窗口布局。它们只证明本地原型的这些交互。

产物均在 `.tmp-shots/design-codex-current/`：

| 产物 | 内容 |
| --- | --- |
| `result.json` | 检查、源码/素材 SHA-256、截图哈希、视口/裁剪/弹窗边界、错误与请求 |
| `settings-*-reference.png` | 设置顶部、General/Appearance 底部、Theme/Font 菜单、Notification/Send message 菜单、宠物与 Browser 下半部 |
| `scheduled*-reference.png` | 空态、默认弹窗及 Advanced；默认弹窗实际边界 680×425 |
| `plugins*-reference.png` | 市场顶部/下半部和无操作提示遮挡的 Slack 详情 |
| `comparisons/*reference-left-prototype-right.png` | 参考在左、原型在右；另存差异图 |
| `comparisons/comparison.json` | 24 组的来源、局限、尺寸、哈希及描述性差异值 |

93 组已生成且尺寸/截图哈希一致，全部标记 **`compared_not_accepted`**。已逐组查看并修正正文布局、字号、分隔线、行高、底部留白、缺失图标、Advanced 箭头、弹窗尺寸、通知/Send message 菜单宽度与选项、快捷键 Customize 展开、中段切片对齐与 Previous tab 绑定等差异；字形、部分图标、品牌画面、原生控件和未参考状态继续列为未完成，不使用白色留白占比形成“1:1 通过”结论。
