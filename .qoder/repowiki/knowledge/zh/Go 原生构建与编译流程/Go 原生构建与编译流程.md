---
kind: build_system
name: Go 原生构建与编译流程
category: build_system
scope:
    - '**'
source_files:
    - go.mod
    - main.go
    - README.md
---

本项目采用最简化的 Go 原生构建方式，未引入 Makefile、Dockerfile、CI/CD 脚本或任何外部构建工具链。

**构建系统概述**
- 使用 Go Modules（`go.mod`）管理模块 `uro-bmc`，依赖 Go 1.24+ 编译器
- 仅依赖 Go 标准库，无第三方依赖，因此无需 go.sum 或 vendor 目录
- 通过 `go build -o uro-bmc .` 直接编译生成单一二进制文件

**关键构建文件**
- `go.mod`：声明模块名 `uro-bmc` 和 Go 版本要求 `go 1.24`
- `main.go`：唯一入口点，包含命令行参数解析、BMC 连接、采集协调逻辑
- `README.md`：记录了唯一的构建命令 `go build -o uro-bmc .`

**构建约定与约束**
- 编译产物为单一可执行文件 `uro-bmc`，无动态链接需求
- 版本信息硬编码在 `main.go` 第 31 行的启动横幅中（`v1.0.0`），非通过 ldflags 注入
- 无交叉编译配置、无多平台构建脚本、无容器化部署定义
- 无测试运行命令、无 lint/check 步骤、无发布流水线

**环境要求**
- 本地需安装 Go 1.24+ 编译器
- 目标 BMC 需支持 Redfish API 并启用 HTTPS
- 网络可达目标 BMC IP

由于项目规模较小且定位为单机采集工具，构建系统保持极简设计，所有构建相关操作均通过 Go 官方工具链完成。