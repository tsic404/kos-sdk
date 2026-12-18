# kos-sdk

KOS 平台项目：作者 SDK、清单结构与打包工具 — 扩展与应用作者接口。

面向为 KOS 编写扩展或窗口应用的作者：声明按框架的封闭字段集合校验，制品经同一条打包路径产出带摘要的包。本仓是 Go 库，不提供运行时入口、安装器或产品页面；SDK 不定义内核语义。

- 设计（内部资料，需 `tsic/kos-design` 仓访问权限；不是使用前提）：该仓 `kos-sdk/` 的范围、契约、验收与决策记录。

## 最小调用：声明 → 打包 → 校验

前置：Go 1.26 或更新（见 `go.mod`），在本仓检出内执行。SDK 未发布版本标签，示例不依赖 `go get`。

把下面的程序保存为 `demo/main.go`，执行 `go run ./demo`：

```go
package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"fmt"
	"io"

	"github.com/tsic404/kos-sdk/packaging"
)

func main() {
	declaration := map[string]any{
		"identifier":       "kos.example.notes",
		"version":          "1.0.0",
		"frameworkVersion": ">=1.0 <2.0",
		"contributions":    map[string]any{},
		"dependencies":     map[string]any{},
		"permissions":      []any{},
		"configuration":    map[string]any{},
		"retention":        []any{},
	}
	assets := []packaging.Asset{{Path: "assets/notes.js", Content: []byte("export {}\n")}}

	pkg, archive, err := packaging.Pack(declaration, assets)
	if err != nil {
		panic(err)
	}
	for _, name := range entryNames(archive) {
		fmt.Println("entry:", name)
	}
	fmt.Println("digest:", pkg.Digest)
	if _, err := packaging.Verify(archive, pkg.Digest); err != nil {
		panic(err)
	}
	fmt.Println("verify: ok")
}

func entryNames(archive []byte) []string {
	reader, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		panic(err)
	}
	var names []string
	tarball := tar.NewReader(reader)
	for {
		header, err := tarball.Next()
		if err == io.EOF {
			return names
		}
		if err != nil {
			panic(err)
		}
		names = append(names, header.Name)
	}
}
```

预期输出（同一输入重复执行得到同一摘要）：

```text
entry: manifest.json
entry: assets/notes.js
entry: digest
digest: sha256:56f9b70537dbf31d1aeec2b9eba7d00df63d6164ee444056cd2cb7a4e7808f32
verify: ok
```

包只含 `manifest.json`、作者资产与 `digest` 三项。`Pack` 成功只说明声明与资产通过校验并产出了包；是否可交付仍以 `Verify` 为准。`Verify` 按安装路径的检查读取同一归档、核对摘要并重新校验声明，读取受默认预算限制（4096 个条目、256 MiB 解压内容），超限按不可读拒绝；`VerifyWithLimits` 可显式给出预算。声明缺必填项、权限名越界、资产路径不在 `assets/` 下，或页面动作角色声明、`runtime.sharedClassDelete`、`matchTargetUID` 与其 `frameworkVersion` 不满足 `KOSD-C-16`/`KOSD-C-18` 时，`Pack` 返回 `*validate.InvalidError` 且不产出包。

构建或单测通过不等于上面的库调用结果；要确认包结构、摘要与校验，按本节执行。摘要的精确计算顺序见[打包参考](docs/reference.md#打包)。

## 文档导航

| 主题 | 权威位置 |
|---|---|
| <a id="模块布局"></a>模块布局 | [模块布局与职责](docs/reference.md#模块布局) |
| <a id="清单结构"></a>清单结构 | [清单字段、贡献与权限](docs/reference.md#清单结构) |
| <a id="扩展接口"></a>扩展接口 | [对象类与控制器声明](docs/reference.md#扩展接口) |
| <a id="客户端"></a>客户端 | [控制面客户端](docs/reference.md#客户端) |
| <a id="应用接口"></a>应用接口 | [窗口握手与消息](docs/reference.md#应用接口) |
| <a id="打包"></a>打包 | [包结构、摘要与读取预算](docs/reference.md#打包) |
| <a id="本地一致性入口"></a>本地一致性入口 | [用例集执行与可比性](docs/reference.md#本地一致性入口) |
| 开发与测试 | [构建、测试与覆盖率](docs/development.md#构建与测试) |

## 边界

- 不定义内核语义或新增扩展点；跨项目语义引用 `KOSD-C-x`，不复制判据。
- 不定义安装路径行为（属 kosd）；打包工具只产出符合包结构的制品，是否被安装路径接受由该路径按 `Verify` 与读取预算判定，见[打包参考](docs/reference.md#打包)。
- 本地一致性入口只给出逐条结果、摘要与可比性，不替代 conformance 套件的结论，也不提供安装路径。

## 构建与测试

```sh
make lint        # gofmt 检查 + go vet
make test        # 全部单测，随实现同包分布
make cover       # 生产包语句覆盖率门槛：原始计数比较，低于 80% 失败
```

覆盖率分母口径、公开面闭合核对与测试命名约定见[开发与测试](docs/development.md#构建与测试)。
