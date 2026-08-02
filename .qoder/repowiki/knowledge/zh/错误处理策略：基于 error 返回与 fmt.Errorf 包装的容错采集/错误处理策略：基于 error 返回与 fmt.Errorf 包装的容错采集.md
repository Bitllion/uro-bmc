---
kind: error_handling
name: 错误处理策略：基于 error 返回与 fmt.Errorf 包装的容错采集
category: error_handling
scope:
    - '**'
source_files:
    - main.go
    - pkg/client/redfish.go
    - pkg/collector/collector.go
    - pkg/model/model.go
---

本仓库采用 Go 标准库的 error 返回值模式进行错误处理，未使用自定义错误类型、panic/recover 或第三方错误库。整体设计围绕「单个采集项失败不影响其他项」的容错原则展开。

**1. 错误传播方式**
- 所有 I/O 和网络操作通过 `fmt.Errorf("...: %w", err)` 包装底层错误，保留错误链（如 `pkg/client/redfish.go` 中的请求创建、HTTP 响应读取、JSON 解析等场景）。
- 上层函数直接 return err，由调用方决定终止还是继续（如 `main.go` 中单主机模式遇到错误直接 `os.Exit(1)`，批量模式仅打印警告并继续）。`TryGet` 方法对 404/405 等状态码返回 nil 而非错误，用于可选资源探测。

**2. 容错架构**
- `collector.CollectAll` 将 CPU、GPU、内存、存储、网卡、传感器等 11 类采集任务以 goroutine 并行执行，每个任务独立捕获 error 并记录到 `model.CollectionResult{Error}` 切片中，互不干扰。
- 采集结果通过 `CollectionResult.Name + Error` 结构统一上报，主流程根据 error 是否为 nil 打印 ⚠️ 失败或 ✅ 完成提示。

**3. 错误分类与语义**
- HTTP 层：区分「创建请求失败」「请求失败」「HTTP 非 2xx 状态码」「JSON 解析失败」四类错误，均包含原始 path 和截断后的响应体。
- 业务层：`readHostsFile` 在文件为空时返回 `fmt.Errorf("主机列表文件为空")`；`GetOemField` 字段不存在时返回 `fmt.Errorf("字段 %s 不存在")`。
- 可忽略错误：`TryGet` 对 404/405 静默返回 nil，体现 Redfish 资源可选性的设计约定。

**4. 约束与约定**
- 不使用 panic/recover：全仓库无 panic 或 recover 语句，所有异常路径均通过 error 返回。
- 错误信息统一使用中文描述，便于运维人员快速定位问题。
- 网络请求超时统一设置为 30 秒（`http.Client.Timeout`），避免长时间阻塞。
- 批量采集模式下，单个主机失败不会中断整个流程，但会输出 ❌ 前缀的错误日志。