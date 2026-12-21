# kos-sdk API 与格式参考

> 本页承接根 README 移出的字段、权限、握手、摘要与一致性入口正文；根 README 只保留读者入口与最小调用。
> 设计依据在 `tsic/kos-design` 仓的 `kos-sdk/`（内部资料，需该仓访问权限；不是使用前提）。

## 模块布局

| 目录 | 模块 | 契约 |
|---|---|---|
| `manifest/` | 清单结构：扩展声明、`App` 清单与声明校验 | `SDK-C-3`，引用 `KOSD-C-18`、`KOSD-C-73` |
| `extension/` | 扩展接口：对象类与控制器声明面 | `SDK-C-1`，引用 `KOSD-C-19`、`KOSD-C-20` |
| `app/` | 应用接口：握手、postMessage 校验与权限 | `SDK-C-1`，引用 `KOSD-C-73`、`KOSD-C-75` |
| `packaging/` | 打包工具：包结构、摘要与校验 | `SDK-C-4`，引用 `KOSD-C-17` |
| `localcheck/` | 本地一致性入口：用例集执行、摘要比对与结论 | `SDK-C-5`，引用 `CONF-AC-1`、`CONF-C-3` |
| `validate/` | 校验问题模型，供上述模块共用 | — |
| `client/` | 客户端库：控制面 API 客户端与错误包络 | `SDK-C-2`，引用 `KOSD-C-12` |

单测与实现同包（`*_test.go`），测试样本与归档读取器在 `internal/sdktest/`；设计与
验收条目通过测试注释中的 TC/AC 编号追溯。

## 清单结构

清单字段集合由框架定义，SDK 只校验与打包：不新增字段、不放宽必填项、缺项不补默认值。

扩展声明（`KOSD-C-18`）的字段集合取框架声明本身的字段集合，产物可直接交给内核
`extension.Parse`：内核以封闭字段集合解析，SDK 自造的字段会让整份清单被拒。

| 字段 | 契约类别 |
|---|---|
| `identifier`、`version` | 标识与版本 |
| `frameworkVersion` | 目标框架 API 版本范围 |
| `apiGroup` | 扩展自己的 API 组；声明对象类时必填，对象类的 `group` 等于它（`KOSD-C-19`） |
| `contributions` | 贡献清单 |
| `dependencies` | 依赖：能力及其版本范围、组件；框架版本在 `frameworkVersion` |
| `permissions` | 权限：每个贡献的读取范围、控制面角色与扩展对象角色写权限 |
| `configuration` | 组件配置结构与状态接口：`schema`、`statusWriters`、`conditions` |
| `retention` | 卸载保留语义：每条 `resource` 的 `keep` 与 `externalReference` |

`contributions` 的类别固定为十项：`objectClasses`、`controllers`、`capabilities`、`pages`、
`settings`、`catalogueSources`、`discoveryAdapters`、`diagnosticAdapters`、`preferences`、`apps`。
`objectClasses`、`controllers`、`apps` 由本 SDK 定义声明面，其余类别的条目由作者按各自契约填写，
SDK 只做结构检查；唯一例外是 `pages` 动作的角色字段，见下。未声明的类别不出现在产物中。

`permissions` 是逐贡献的数组；读取范围按框架的 `readScope.groups` 与 `readScope.kinds` 给出，
kind 的 `group` 省略或留空表示核心组（如 `Event`、`Node`），不必发明占位组名。

页面动作的角色准入按 `KOSD-C-18` 校验（`SDK-C-3`）。新键 `requiredRoles` 是精确角色集合：
元素为区分大小写的 `Owner`、`Member`、`Guest`，不得重复；`[]` 不准入任何角色，与缺项是两种
声明，都不补默认值。旧键 `requiredRole` 只在 `requiredRoles` 缺项时生效，空字符串不另限角色。
`null`、非数组、元素越界、两键并存（旧键为空字符串也算）都判清单无效，诊断指向具体页面、
动作与字段。

任一动作出现 `requiredRoles`（含 `[]`、`null`）时，`frameworkVersion` 必须非空、可满足，且在
框架 API 的主次版本轴上只允许 `1.2` 及以上（`KOSD-C-16`）。轴是离散的：`>1.1` 起于 `1.2`，
`>1.2 <1.3` 在轴上没有可用版本，判不可满足。`1.2`、`>=1.2 <2.0` 合格，`>=1.0 <2.0` 与缺项
不合格。拒绝时诊断定位 `frameworkVersion`，给出声明的范围（或缺项、`null` 等坏值）和
`requiredRoles` 所需的最低版本 `1.2`。打包走同一校验：失败不产出制品与摘要，合规包内清单
保留缺项、`[]` 与非空集合三种形态并照常纳入摘要。

声明控制器的 `runtime.sharedClassDelete`（显式声明即计入，含 `[]`；字段缺项不触发）或把某个引用
条目的 `matchTargetUID` 设为 `true` 时，`frameworkVersion` 还必须非空、可满足，且在轴上不包含
低于 `1.3` 的版本（`KOSD-C-16`）。字段首次由框架 API `1.3` 支持；`>=1.2 <2.0` 与缺项不合格，
`1.3`、`>=1.3 <2.0` 合格。拒绝时诊断同样定位 `frameworkVersion`，指出所用字段
（`runtime.sharedClassDelete` 或 `matchTargetUID`）与最低版本 `1.3`；两个下限同时不满足时，
诊断分别给出 `requiredRoles` 的 `1.2` 与 1.3 字段的 `1.3`，不因较高下限覆盖较低门槛。打包不产出
制品与摘要。`sharedClassDelete` 的每项是 `{group, resource}`，缺项或 `[]` 不申请权限；`[]` 仍是
显式声明，合规制品保留 `[]` 并照常纳入摘要；通配、子资源、重复项与空字符串判无效。引用条目启用
UID 匹配时须同时声明被引用对象的 `group` 与 `kind`，并保持对象形态；路径字符串形态不能携带该开关。

`App` 清单（`KOSD-C-73`）是独立 UI 文档声明，不是 `Page` 的变体：

- 必填：`id`、`name`、`version`、`icon`、`entry`、`window`、`permissions`。
- `window` 必填：`width`、`height`、`minWidth`、`minHeight`（像素）、`resizable`、`mode`、`defaultState`。
- 可选：`backend`（出现时声明 `type` 与 `health`）、`deepLinks`；缺席即 UI-only、无深链。
- `permissions` 可空：`null` 与 `[]` 同解，产物写 `[]`；字段缺席仍判无效。
- `entry` 是独立 origin 上的 HTTPS 地址，不带用户凭据。

`App` 权限名取固定集合（`KOSD-C-75`）：

| 契约中的权限 | 清单中的名字 |
|---|---|
| 通知 | `notifications` |
| 剪贴板读 | `clipboard-read` |
| 剪贴板写 | `clipboard-write` |
| 文件选择 | `file-picker` |
| 外部链接 | `external-link` |

`ValidateExtensionManifest` 与 `ValidateAppManifest` 返回清单或问题列表；问题逐条给出路径、错误码
与说明，指出缺失项（`missing-field`）、越界项（`invalid-value`、`permission-not-in-set`）或未定义字段
（`unknown-field`）。失败结果不携带清单，打包工具不得从失败结果产出可安装工件。

## 扩展接口

- `DeclareObjectClass`：扩展对象类声明，字段为 `group`、`kind`、`resource`、`versions`、
  `namespaced` 与 `references`；引用条目给出 `path`、`group`、`kind`，并可声明 `matchTargetUID`
  启用按目标 UID 匹配（`KOSD-C-98`）；启用时 `group` 与 `kind` 必填。对象类属于扩展自己的
  API 组，不得使用内核十类 kind（`KOSD-C-01`、`KOSD-C-19`）。
- `DeclareController`：扩展控制器声明，字段为 `id`、`manages`、`observes`、`scope` 与 `runtime`。
  `manages` 列出它服务的对象类，不得包含内核 kind 或核心 `Event`（`KOSD-C-20`、`KOSD-C-78`）；
  `observes` 列出触发控制器轮次的类，可以包含内核 kind，内核类用内核组；核心 `v1` `Event`
  是唯一允许使用空组的观察项 `{"group":"","kind":"Event"}`，且清单的读取范围必须含同一精确类
  （`KOSD-C-78`、`KOSD-C-79`、`KOSD-C-106`）；`scope` 按 API 组、下游 kind 与命名空间给出写入范围，不得包含
  内核 kind（`KOSD-C-03`、`KOSD-C-20`）；`runtime` 可选，声明该控制器安装时启动的独立后端，
  其 `image` 必须是 `repository@sha256:<64 位十六进制>` 的摘要固定形式，只有 tag 的引用被拒绝；
  `sharedClassDelete` 按 `{group, resource}` 逐类申请单对象删除，须由安装方另行批准
  （`KOSD-C-106`、`KOSD-C-107`）；缺项或 `[]` 不申请权限，但显式 `[]` 计入框架 `1.3`
  门禁并由制品保留。
- 两个函数在非法输入上返回 `InvalidError`，其 `Issues` 与校验结果同构。

## 客户端

客户端是控制面 API 的作者侧出口，只做请求构造与响应解码：

- 错误包络的字段集合原样交给作者，错误代码与失败阶段不改写，可重试标记保留。
- 分页与过滤参数由作者显式给出；不隐式翻页，也不合并多页结果。
- 不缓存写请求结果，不替作者重试。

## 应用接口

窗口应用经 `ready` / `init` 握手取得自己的短期令牌、主题与可用能力（`KOSD-C-75`），并在存活期间上报
存活与未保存（`KOSD-C-81`）。

- `Window.Ready` 产出应用的 `ready`；`Host.Receive` 只回答来源为清单 `entry` 的 origin、发送者为所嵌入
  窗口的 `ready`，且每个窗口实例只回答一次。origin 归一化丢弃 https 默认端口 443，其余端口保留。
- `Host` 的答复是 `Delivery`：目标 origin 恒为应用 origin，SDK 不产出通配来源。
- `Window.Accept` 只接受来自控制台 origin 与父窗口、结构为 `init`、令牌未过期且权限名在固定集合内的答复。
- 消息字段集合与控制台的 wire 一致：`ready` 是 `type` 与可选的 `window`；`init` 是 `type`、不透明字符串
  `token`、字符串 `theme`、`capabilities` 与顶层 `expiresAt`。未知消息、来源不符与多余字段一律忽略，
  应用没有向控制台传递 HTML 或脚本的通道。
- 可用能力 = 清单声明的权限 ∩ 该窗口已确认的权限，按固定集合顺序给出；未声明的权限不可用。
- 令牌是不透明字符串，绑定账号、应用、窗口实例、权限与到期时间；绑定由控制台在令牌被使用时校验，
  应用侧只能校验结构与到期时间。
- `Window.Ready`、`Window.Alive` 与 `Window.Unsaved` 都带窗口实例 `window`。`Window.Alive` 按
  `AliveInterval` 上报，间隔小于控制台的判定窗口；`Window.Unsaved(true)` 否决窗口的第一次关闭。
- 接口面不含读取控制台会话的入口：`app` 包只依赖清单类型，模块不引入集群客户端或 Cookie 存储。

## 打包

打包只有一条路径，第一方与第三方共用（`SDK-C-4`，引用 `KOSD-C-17`）。工具只接收清单与作者随包声明的资产，
不读产品身份与安装来源，因此同样的清单与资产产出同样的包。

包结构固定，除下列条目外不写任何内容：

| 条目 | 内容 |
|---|---|
| `manifest.json` | 校验后的扩展声明，字段集合与 `KOSD-C-18`、`KOSD-C-73` 相同 |
| `digest` | 包摘要，`sha256:<hex>` |
| `assets/<path>` | 作者声明的 UI 资产，路径必须位于 `assets/` 之下 |

包摘要覆盖 `manifest.json` 与全部 UI 资产，按固定顺序计算：

1. 先加入 `manifest.json` 条目；
2. 再按路径升序加入每个 `assets/<path>` 条目；
3. `digest` 条目不参与。

每条记录先写入 `<名字> <十进制字节长度>\n`，再紧跟该条目的原始内容字节；对整串做 SHA-256，写作
`sha256:<小写十六进制>`。`manifest.json` 取归档中的原始字节，不是重新格式化后的清单。任一资产或清单变化
都改变摘要，重命名资产也改变摘要。README 的最小调用示例按此顺序复算得到
`sha256:56f9b70537dbf31d1aeec2b9eba7d00df63d6164ee444056cd2cb7a4e7808f32`。

`Pack` 成功不是验证通过：它只表示声明与资产通过校验并产出了包。`Pack` 在校验失败或资产不可用时返回
`*validate.InvalidError` 且不产出包：资产路径必须位于 `assets/` 之下且不得重复；`App` 的 `icon` 若指向包内资产，
该资产必须随包提供。

`Verify` 是安装路径对包所做的检查：只接受上述结构，摘要必须覆盖清单与全部资产，声明仍然有效；
读取受预算约束，默认最多 4096 个条目、256 MiB 解压内容，超限的包按不可读拒绝且不返回部分内容。
调用方可用 `VerifyWithLimits` 显式给出条目数与内容字节预算（可收紧或放宽）。`expected` 按解析后的摘要比较，
大小写不影响结果。

## 本地一致性入口

`localcheck` 让作者在本机运行与 conformance 套件相同的用例集（`SDK-C-5`，引用 `CONF-AC-1`、`CONF-C-3`）。
入口复用套件的用例集与摘要判定，不另设通过标准：

- 用例集由套件提供：每条用例带所属组（能力、Provider、扩展、应用）、它验证的契约条目、判据版本与检查。
  入口不增删用例，报告按四组列出，逐条给出结果。
- 用例集摘要覆盖用例集合与每条用例的判据版本，与用例的书写顺序无关；摘要与发行版记录的摘要一致时结论可比。
- 结论取 `passed`、`failed`、`incomparable`：摘要不一致时记为不可比，同时给出运行摘要与发行版摘要，
  不记为通过或失败；可比但存在未通过或未执行用例时记为未通过。
- 未通过项与未执行项分列，未运行的用例不计入通过；单条用例失败不中止运行，其余用例照常给出结果。
- 用例集不合法（空集、组越界、缺契约归属、缺判据版本、重复 id、缺检查）时不产出报告。
