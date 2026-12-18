# Cocos Project · Reasonix 插件

不打开 Cocos Creator，直接在 Reasonix 里读写项目文件。它不依赖编辑器进程、不加载引擎，只解析 `.scene` / `.prefab` / `.anim` / `.mtl` 的 JSON 和 `.meta` 的 uuid 索引。

## 工具

### 项目与资源

| 工具 | 作用 |
|---|---|
| `cocos_list` | 列出 assets 下所有 `.scene` / `.prefab` |
| `cocos_summary` | 元素数、节点数、组件类型统计、脚本类型解析、资源引用数 |
| `cocos_script_index` | 脚本 CID → 类名/路径；可按 class、cid、path 过滤 |
| `cocos_asset_resolve` | uuid/压缩 CID ↔ 路径，支持 `@子资源` |
| `cocos_asset_refs` | 反查资源被哪个场景/prefab、节点、组件属性引用 |
| `cocos_validate` | 校验悬空 `__id__`、父子/组件不对称、重复 `_id`/`fileId`、缺失资源 |

### 节点与组件

| 工具 | 作用 |
|---|---|
| `cocos_nodes` | 节点路径、激活状态、组件类型；`verbose` 解析类名，`transform` 返回局部/世界变换 |
| `cocos_component_get` | 读组件属性；`props` 用点路径；组件支持类名、脚本路径或 CID |
| `cocos_component_set` | 改已有属性；`asset` 可直接写资源引用；默认预览，`apply=true` 才写盘 |
| `cocos_component_add` | 添加组件；类名/脚本路径会解析为 CID |
| `cocos_component_delete` | 删除组件 |
| `cocos_node_create` | 创建节点；省略 parent 时挂到场景/prefab 根 |
| `cocos_node_delete` | 删除节点及其子树、组件、prefab 信息 |
| `cocos_node_update` | 改名、激活、局部/世界变换、layer、mobility、reparent、兄弟顺序 |

### 预制体

| 工具 | 作用 |
|---|---|
| `cocos_prefab_create` | 节点子树导出为独立 `.prefab` 并生成 `.meta` |
| `cocos_prefab_instantiate` | 把 `.prefab` 实例化到场景/另一个 prefab；`unpacked` 可展开为普通节点 |
| `cocos_prefab_apply` | 把实例上的属性修改写回源 prefab 资源 |
| `cocos_prefab_revert` | 用源 prefab 覆盖实例上的修改 |
| `cocos_prefab_unpack` | 解除实例绑定，使其成为普通节点 |

### 资产与批量

| 工具 | 作用 |
|---|---|
| `cocos_asset_get` | 读 `.anim` / `.mtl` / `.json` 的完整内容或点路径 |
| `cocos_asset_set` | 改 `.anim` / `.mtl` / `.json` 的点路径；默认预览 |
| `cocos_asset_replace` | 全项目替换资源引用，保留 `@子资源` 后缀 |
| `cocos_batch` | 批量执行 component_set / node_update / asset_set，返回逐文件 diff |
| `cocos_diff` | 比较两个 JSON 文件，返回 JSON Pointer 风格差异 |

### 场景与安全

| 工具 | 作用 |
|---|---|
| `cocos_scene_create` | 创建 `.scene` 与 `.meta` |
| `cocos_scene_copy` | 复制场景并生成新 uuid |
| `cocos_scene_rename` | 重命名场景与 `.meta`，默认保留 uuid |
| `cocos_backups` | 列出或恢复写操作备份 |

模型侧名称按插件命名规则通常为 `ext__cocos-project__cocos_summary` 这类形式。

## 为什么这样可行

Cocos 3.x 的 `.scene` / `.prefab` 是 JSON 数组，节点和组件通过 `__id__` 索引互相引用，资源通过 `__uuid__` 引用。读取节点树、改属性、解析资源引用都不需要引擎：

- 76 个场景/预制体、9864 个元素，一次全量扫描约几十毫秒；
- `.meta` 的 `uuid` 与 `subMetas` 足以解析主资源、`@子资源` 和压缩 CID；
- 写入时保持 JSON 结构，只替换目标属性。

自定义脚本组件在序列化数据里的 `__type__` 是脚本 uuid 的 23 字符压缩 CID，不是 TypeScript 类名。`cocos_script_index` 扫描脚本 `.meta` 并解析 `@ccclass('Name')` 建立映射；没有显式 `@ccclass` 时回退到文件名。场景里出现的 CID 会随 `cocos_nodes --verbose`、`cocos_component_get` 一起解析。

结构变更遵循序列化规则：

- 数组索引就是 `__id__`；删除元素后重建紧凑数组并重映射引用。对象属性上的失效引用置 `null`，数组里的失效引用移除。
- 场景内节点/组件 `_id` 是 22 字符压缩 uuid；`.prefab` 内 `_id` 为空串，节点带 `cc.PrefabInfo`、组件带 `cc.CompPrefabInfo`，`fileId` 也是 22 字符压缩 uuid。
- 创建 `.meta` 时写齐 `ver / importer / imported / uuid / files / subMetas / userData`，`ver` 优先从同 importer 的既有资源探测。

## 写操作与备份

所有写操作默认只预览，`apply=true` 才落盘。写入前会：

- 比较文件指纹；加载后被外部修改时默认拒绝，`force=true` 才覆盖；
- 把原文件备份到系统临时目录下的 `cocos-project-backups/<项目哈希>/<时间戳>/`；
- 通过同目录临时文件替换，尽量保持原缩进和末尾换行。

`cocos_backups` 的 `list` 返回备份；`restore` 可按时间戳恢复全部文件，或用 `file` 只恢复一个。

## 使用示例

```json
{ "file": "assets/scene/scene.scene", "verbose": true, "transform": true }
```

```json
{
  "file": "assets/bundle/editor/comp/EditorCarItem.prefab",
  "node": "EditorCarItem/color",
  "component": "cc.Sprite",
  "props": "_color,_sizeMode"
}
```

```json
{
  "file": "assets/bundle/editor/comp/EditorCarItem.prefab",
  "node": "EditorCarItem/color",
  "component": "cc.Sprite",
  "prop": "_spriteFrame",
  "asset": "assets/textures/icon.png@f9941",
  "apply": true
}
```

```json
{
  "file": "assets/scene/scene.scene",
  "prefab": "assets/prefabs/Item.prefab",
  "parent": "Canvas/List",
  "name": "Item_01",
  "apply": true
}
```

`file` 用相对路径时按当前 Reasonix 会话工作区解析；跨项目使用 `projectRoot`。

## 边界

- `cocos_prefab_apply` / `revert` 只覆盖属性层；`mountedChildren`、`mountedComponents`、`removedComponents`、`removedNodes` 等结构 override 只返回 warning，仍需编辑器处理。
- prefab 实例化的序列化格式已按 Cocos 3.x 规则实现，但尚未像 `prefab-create` 那样用真实引擎做反序列化验证；首次在项目中批量使用前建议先打开一次场景确认。
- `.anim` / `.mtl` 通过通用 JSON 点路径读写，不做关键帧、曲线或材质语义封装；effect 编译仍需要引擎。
- 只支持 Cocos Creator 3.x。2.x 的 `.fire` 与序列化格式不同。
- 资源导入编译（图片/材质/effect）、烘焙、截图、构建产物、运行时调试需要引擎，本插件不提供。
- 依赖 Node.js 在 `PATH` 中（Cocos 项目用户通常已有），插件二进制本身是 Go。
- 未解析到 `.meta` 的子资源 uuid 会在校验中报 `MISSING_SUB_ASSET` / `MISSING_ASSET`；通常意味着引用已悬空或资源被重新导入。

## 构建

```powershell
pwsh .\build.ps1
```

```sh
./build.sh
```

产物：`bin/cocos-project.exe`（Windows）或 `bin/cocos-project`。

## 安装

```powershell
reasonix plugin install .\plugs\cocos-project --dry-run
reasonix plugin install .\plugs\cocos-project --yes
```
