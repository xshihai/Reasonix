---
owner: "@esengine"
backup: "@SivanCola"
status: active
reviewed: 2026-12-04
---

# plugs/

随仓库一起维护的 Reasonix 插件。每个子目录是一个可直接安装的插件包（含 `reasonix-plugin.json`），
和 `examples/` 里的教学 kit 的区别是：这里的插件是给日常用的，装上就常驻。

| 插件 | 入口 | 模型可调用的工具 |
| --- | --- | --- |
| [`tapd`](tapd/) | 工作台页面「TAPD」，安装后可随时手动打开 | `tapd_query_stories`、`tapd_get_story` |

通用约定：

- 入口靠 manifest 里的 `runtime.ui.surfaces`（`placement: workbench`、`render: web`）声明，
  不依赖某个会话的发布；声明只进入可打开页面目录，不会在新会话里自动开标签。
- `icon` 可写 Studio 图标名（如 `plug`），也可写插件内相对路径（如 `web/icon.svg`）；
  图片支持 SVG、PNG、JPEG、WebP、GIF，没写或读不到就用默认插件图。
- 用户在工作台「+ / 新建标签」里选一个页面才打开；关闭标签会同步移除会话记录。
- 凭据一律走 `secrets` capability，由 `reasonix plugin secret set <插件名> <KEY>` 设置，
  页面和模型都看不到值本身。
- `runtime.command` 写不带平台后缀的 `${REASONIX_PLUGIN_ROOT}/bin/<名字>`：Windows 构建产
  `<名字>.exe`，由宿主按平台补后缀，POSIX 启动的就是同名文件。一份 manifest 两端通用，
  不要在 manifest 里写死 `.exe`；同理 README 也不要让人改 manifest。
- 需要把页面上的内容交给当前会话时，声明 `session.submit` 并用 SDK 的 `extension.HostSession{}.SubmitPrompt`。
