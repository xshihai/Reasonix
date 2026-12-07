# TAPD 我的工作

Reasonix 工作台插件，默认列出指定项目里分配给指定用户的需求、缺陷和任务；点击标题读取详情，可发送到当前会话或以 Plan 模式发送。插件只读，不修改 TAPD。

## 构建与安装

在工作区根目录（同时包含 `TAPD` 和 `Reasonix`）运行：

```powershell
pwsh ./TAPD/build.ps1
reasonix plugin install ./TAPD --dry-run
reasonix plugin install ./TAPD --yes
```

sidecar 编译时依赖 `../Reasonix/sdk/go`；若移动插件目录，请相应调整 `sidecar/go.mod`。macOS/Linux 可运行 `./TAPD/build.sh`。

## 配置

在 TAPD「我的设置 → 个人访问令牌」创建个人访问令牌。打开插件右上角「设置」，只填令牌并保存，重启 Reasonix 后插件会自动读取当前用户名（`users/info`）和可访问项目（`workspaces/user_participant_projects`），不需要手填项目 ID。

设置里的「项目」下拉默认是「全部项目」，插件会汇总所有项目里分配给我的需求、缺陷和任务；也可以选单个项目只看该项目。选中的项目随每次列表请求传入，不作为凭据保存。

配置由插件页面通过专用 `window.reasonix.secrets` 通道交给 Reasonix 保存，不经过模型、会话 RPC 或工具轨迹。已有密码不会回显，输入框留空保留已有值。保存后重启 Reasonix，插件在启动时接收新配置；页面明确区分“已保存”和“已生效”。

**客户端要求：**需要包含本次新增 secret bridge 与 HTTP 服务接口的 Reasonix 客户端。仅更新 TAPD 插件不能让旧客户端支持此功能；旧客户端页面会提示更新，不会要求用户执行 CLI 命令。

在工作台「新建标签」打开 TAPD。查询范围为一个项目中以该用户为当前处理人的需求、缺陷和任务，不保证与 TAPD 官方“我的工作”页面的待办语义完全一致。每页分别查询三种类型各 30 条；权限不足或任何一种查询失败时会显示错误，不会伪装成空结果。

接口依据：[需求](https://open.tapd.cn/document/api-doc/API文档/api_reference/story/get_stories.html)、[缺陷](https://open.tapd.cn/document/api-doc/API文档/api_reference/bug/get_bugs.html)、[任务](https://open.tapd.cn/document/api-doc/API文档/api_reference/task/get_tasks.html)。项目权限、用户字段匹配及各接口访问权限需在实际 TAPD 租户验证。
