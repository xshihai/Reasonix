---
owner: "@esengine"
backup: "@SivanCola"
status: active
reviewed: 2026-12-04
---

# tapd

TAPD 需求插件：一个可随时手动打开的工作台页面 + 两个模型可直接调用的查询工具。

| 要求 | 靠什么满足 |
| --- | --- |
| 安装后随时能打开 | `reasonix-plugin.json` 里 `runtime.ui.surfaces` 声明了 `board` 页面；入口进入工作台的新建标签列表，不依赖插件先发布，也不会在新会话里自动开标签 |
| 任何会话都能打开 | 页面请求按面板自己的 runtime 路由（`/rt/<id>/...`），打开记录在会话内回放；没有数据时页面显示错误而不是入口消失 |
| 模型直接访问 TAPD 数据 | `runtime.tools` 声明 `tapd_query_stories` / `tapd_get_story`，sidecar 用 SDK 的 `Options.Tools` 提供；模型看到的是 `ext__tapd__tapd_query_stories`，经 `use_capability` 调用 |

## 它能做什么

- 工作台「TAPD」页：列出需求，按状态、关键字筛选，点标题看描述。
- 每条需求有「发给当前会话」：sidecar 把这条需求整理成一条提示词，排进当前会话的输入队列。
- 「用 Plan 模式发送」：同一条需求，但只让这一轮走 Plan 工作流（规划 → 批准 → 执行），不改动用户的 Plan 设置。
- 模型侧工具：
  - `tapd_query_stories`：按状态 / 处理人 / 迭代 / 关键字查需求列表，返回 id、标题、状态、处理人、优先级、摘要。
  - `tapd_get_story`：按 id 读一条需求的完整描述（已去掉 HTML）。

工具都是只读的；插件不会改 TAPD。

## 安装

```powershell
# 1. 构建 sidecar（同时跑测试）：Windows 产出 bin\tapd.exe
pwsh .\plugs\tapd\build.ps1

# 2. 先预览，再安装
reasonix plugin install .\plugs\tapd --dry-run
reasonix plugin install .\plugs\tapd --yes
```

安装完，工作台「新建标签」里就有「TAPD」页，点一下才打开。没配凭据时页面显示**示例数据**（并标明是示例），可以先看样子。

macOS / Linux 用 `./build.sh`，产出 `bin/tapd`（mac 上还要按机器架构交叉编译，见下）。manifest 里写的是不带后缀的 `bin/tapd`，Windows 由宿主解析到 `bin/tapd.exe`，**两个平台共用同一份 manifest，不用改**。

```sh
./plugs/tapd/build.sh          # 本机架构，含测试

# 在别的机器上给 mac 产出二进制（交叉编译不跑测试，所以不走 build.sh）
cd plugs/tapd/sidecar && CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -o ../bin/tapd .
```

从 zip 分发出去的二进制在 mac 上会被打上 quarantine，要么签名/公证，要么让用户执行
`xattr -d com.apple.quarantine bin/tapd` 再装。

## 配置 TAPD 凭据

TAPD 开放平台用 API 账号做 Basic Auth（`api_user:api_password`，由公司管理员在 TAPD 里创建），外加项目 ID。

```powershell
"api_user"      | reasonix plugin secret set tapd TAPD_API_USER
"api_password"  | reasonix plugin secret set tapd TAPD_API_PASSWORD
"62428315"      | reasonix plugin secret set tapd TAPD_WORKSPACE_ID
```

三项都设置后，页面和工具改用真实数据（来源显示为「TAPD · 项目 <id>」）。只读 `GET https://api.tapd.cn/stories`。

接口依据：<https://o.tapd.cn/document/api-doc/API文档/api_reference/story/get_stories.html>

## 页面里的 RPC

页面通过 `window.reasonix.rpc(method, args)` 调用，方法在 manifest 的 `runtime.rpc` 里声明：

| 方法 | 参数 | 返回 |
| --- | --- | --- |
| `tapd.stories` | `{keyword, status, owner, iterationId, limit, page}` | `{source, workspaceId, total, page, stories[]}` |
| `tapd.story` | `{id}` | 一条需求，含 `description` |
| `tapd.send` | `{id}` 或 `{text}`，可选 `mode`（`"plan"` 让本轮走 Plan 工作流） | `{queued, refused, prompt}` |
| `tapd.config` | `{}` | `{source, workspaceId}` |

`tapd.send` 的 `refused` 取值：`submit_per_turn`（本轮已有插件提交）、`submit_bytes`（过长）、`no_session`（没有会话）。

## 目录

```
reasonix-plugin.json   manifest：声明页面、RPC、工具、capability
sidecar/               Go sidecar（独立 module，引用 sdk/go）
web/                   工作台页面（index.html + page.js + page.css）
build.ps1 / build.sh   构建到 bin/
```
