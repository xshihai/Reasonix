---
owner: @esengine
backup: @SivanCola
status: active
reviewed: 2026-12-04
---

# TAPD 看板 · 页面插件示例

一个把「工作台页面」这条路走完的最小插件：声明式 manifest + 一个自己的页面 + 一个只负责把页面挂上去的运行时。

```
reasonix-plugin.json   # v2 manifest：workbench 落点、render=web、entry=web/index.html
web/                   # 页面：index.html / page.js / page.css（脚本必须是外部文件，CSP 禁内联脚本）
sidecar/               # 运行时：session.start 时 PublishPage，把页面放进工作台
```

## 跑起来

```powershell
# 1. 构建运行时（Windows 下产出 bin\tapd-board.exe，与 manifest 里的 command 对齐）
cd examples\tapd-board-kit\sidecar
go build -o ..\bin\tapd-board.exe .

# 2. 安装这个插件（目录即包）
reasonix plugin install examples\tapd-board-kit

# 3. 启动后：工作台会出现「TAPD 看板」页；rail 上会有一条由 manifest 声明的入口
```

宿主侧的链路（已经实现并有测试钉住）：

1. manifest 校验 `placement=workbench` 必须配 `render=web` 且有 `entry`。
2. 运行时在 `session.start` 里 `HostUI.PublishPage` 发出一张带 `entry` 的 view。
3. 前端把它收进 `session.workbench` 并开成 `extension` tab。
4. 桌面端用 `WebContentsView` 从 `reasonix-plugin://tapd-board/web/index.html` 载入页面。

## 页面怎么取数据

页面不持有任何凭据，它只会说「调用我自己的某个方法」：

1. `page.js` 调用 `window.reasonix.rpc("tapd.stories", { limit: 50 })`。
2. 这个对象由桌面端注入的 preload（`desktop/electron/src/pluginpreload.js`）提供，只暴露 `rpc` 一个函数。
3. 主进程按**发送方**认出这是哪个插件的页面，用自己持有的 token 发 `POST /plugins/tapd-board/rpc`。
4. 内核把调用交给该插件运行时的 `extension/rpc/call`，运行时的 `tapd.stories` 返回数据；方法没在 manifest 的 `runtime.rpc` 里声明时，即时拒绝 `unknown_method`。

所以页面拿到的是运行时的答案，看不到 token、看不到内核端口，也够不到别的插件。

## 页面能做什么

- 页面跑在**自己的源**（`reasonix-plugin://tapd-board`）里，`sandbox: true`、`contextIsolation: true`、无 Node、无弹窗、无权限；CSP 是 `default-src 'none'`，脚本只能来自插件自己，样式可内联，`img` 可走 `https:`。
- 网络出口是放开的：页面可以直接 `fetch` 任意 https 服务（和运行时本身的能力一致）。示例页面优先走 broker，拿不到时退回内置样例并在底部注明来源。
- 运行时通过 `REASONIX_SECRET_TAPD_TOKEN` 读 key（见 `sidecar/main.go` 的 `tokenConfigured`）。key 由宿主在启动时注入环境变量，页面永远看不到它：

  ```powershell
  "your-token" | reasonix plugin secret set tapd-board TAPD_TOKEN
  ```

## 换成真实 TAPD

只需要改一处：`sidecar/main.go` 的 `stories()` 换成用 `REASONIX_SECRET_TAPD_TOKEN` 请求 TAPD 的列表接口。页面、manifest、桥都不用动。
