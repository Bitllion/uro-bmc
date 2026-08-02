---
kind: dependency_management
name: Go 模块依赖管理
category: dependency_management
scope:
    - '**'
source_files:
    - go.mod
---

本项目采用 Go 语言原生模块系统进行依赖管理，整体策略极为精简：

1. **模块声明**：根目录 `go.mod` 定义模块名为 `uro-bmc`，指定 Go 版本为 `1.24`。由于项目仅使用标准库（`net/http`、`crypto/tls`、`encoding/json`、`flag`、`os`、`time` 等），未引入任何第三方依赖，因此 `go.mod` 中除 module 和 go 指令外无 `require` 或 `replace` 语句。

2. **无锁文件与 vendoring**：仓库中不存在 `go.sum` 文件，也未使用 `vendor/` 目录进行依赖锁定或打包。这意味着构建完全依赖 Go 的远程模块代理机制（GOPROXY）拉取依赖，但由于无外部依赖，实际不会触发任何网络请求。

3. **私有仓库与代理配置**：未发现 `.gitignore`、`go.work`、`GOPRIVATE` 环境变量或私有注册表相关配置，表明项目不依赖企业私有 Go 模块源。

4. **依赖范围约束**：所有业务逻辑均通过相对路径导入本地包（`uro-bmc/pkg/client`、`uro-bmc/pkg/collector`、`uro-bmc/pkg/output`），无任何跨模块的外部依赖引用，依赖边界清晰且封闭。

5. **构建与发布**：由于零外部依赖，该项目的二进制可完全静态编译，无需考虑依赖冲突或版本漂移问题，适合直接分发单文件可执行程序。

总结：这是一个极简的 Go 单二进制工具，依赖管理几乎等同于“无依赖”——仅通过 `go.mod` 声明模块名与 Go 版本，不引入任何第三方库，也不维护依赖锁文件或 vendoring 目录。