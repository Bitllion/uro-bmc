# GPU监控

<cite>
**本文引用的文件**   
- [main.go](file://main.go)
- [pkg/client/redfish.go](file://pkg/client/redfish.go)
- [pkg/collector/gpu.go](file://pkg/collector/gpu.go)
- [pkg/collector/collector.go](file://pkg/collector/collector.go)
- [pkg/model/model.go](file://pkg/model/model.go)
</cite>

## 目录
1. [简介](#简介)
2. [项目结构](#项目结构)
3. [核心组件](#核心组件)
4. [架构总览](#架构总览)
5. [详细组件分析](#详细组件分析)
6. [依赖关系分析](#依赖关系分析)
7. [性能考虑](#性能考虑)
8. [故障排查指南](#故障排查指南)
9. [结论](#结论)
10. [附录](#附录)

## 简介
本文件为 URO BMC 项目的 GPU 监控功能提供全面文档，涵盖以下方面：
- 监控指标：GPU 利用率、显存使用、温度、功耗
- 数据采集：通过 Redfish 接口获取 GPU 硬件状态
- 数据模型与序列化：统一的数据结构与序列化处理
- 配置项与采样间隔：可配置的采集周期与优化策略
- API 调用示例与错误处理模式
- 健康检查、异常检测与告警规则
- 多 GPU 环境下的监控策略与数据聚合方法

## 项目结构
本项目采用分层组织方式，围绕“客户端采集—数据模型—输出”的链路实现 GPU 监控。关键目录与职责如下：
- pkg/client：Redfish 客户端封装，负责与 BMC 的 Redfish 服务通信
- pkg/collector：采集器集合，包含 CPU、固件、GPU、传感器、存储、系统等模块
- pkg/model：数据模型定义与序列化逻辑
- main.go：应用入口，初始化并启动各采集任务

```mermaid
graph TB
A["main.go<br/>应用入口"] --> B["pkg/collector/collector.go<br/>采集调度"]
B --> C["pkg/collector/gpu.go<br/>GPU 采集器"]
C --> D["pkg/client/redfish.go<br/>Redfish 客户端"]
C --> E["pkg/model/model.go<br/>数据模型与序列化"]
D --> F["BMC Redfish 服务"]
E --> G["输出层Prometheus/日志等"]
```

图表来源
- [main.go](file://main.go)
- [pkg/collector/collector.go](file://pkg/collector/collector.go)
- [pkg/collector/gpu.go](file://pkg/collector/gpu.go)
- [pkg/client/redfish.go](file://pkg/client/redfish.go)
- [pkg/model/model.go](file://pkg/model/model.go)

章节来源
- [main.go](file://main.go)
- [pkg/collector/collector.go](file://pkg/collector/collector.go)
- [pkg/collector/gpu.go](file://pkg/collector/gpu.go)
- [pkg/client/redfish.go](file://pkg/client/redfish.go)
- [pkg/model/model.go](file://pkg/model/model.go)

## 核心组件
- Redfish 客户端（pkg/client/redfish.go）
  - 负责建立与 BMC Redfish 服务的连接、认证、请求发送与响应解析
  - 暴露统一的设备资源访问能力，供上层采集器调用
- GPU 采集器（pkg/collector/gpu.go）
  - 周期性拉取 GPU 指标：利用率、显存占用、温度、功耗
  - 将原始数据映射到统一数据模型，并进行必要的校验与转换
- 数据模型（pkg/model/model.go）
  - 定义 GPU 指标的结构体、枚举与序列化格式
  - 提供序列化工具函数，便于输出到监控系统或日志
- 采集调度（pkg/collector/collector.go）
  - 管理采集任务的生命周期、并发控制与错误重试
  - 协调不同采集器之间的执行顺序与资源使用

章节来源
- [pkg/client/redfish.go](file://pkg/client/redfish.go)
- [pkg/collector/gpu.go](file://pkg/collector/gpu.go)
- [pkg/model/model.go](file://pkg/model/model.go)
- [pkg/collector/collector.go](file://pkg/collector/collector.go)

## 架构总览
下图展示了从应用入口到 Redfish 服务的数据流与组件交互关系。

```mermaid
sequenceDiagram
participant App as "应用入口<br/>main.go"
participant Scheduler as "采集调度<br/>collector.go"
participant GPUCollector as "GPU采集器<br/>gpu.go"
participant Client as "Redfish客户端<br/>redfish.go"
participant BMC as "BMC Redfish服务"
participant Model as "数据模型<br/>model.go"
App->>Scheduler : "初始化并启动采集任务"
Scheduler->>GPUCollector : "按周期触发采集"
GPUCollector->>Client : "请求GPU资源信息"
Client->>BMC : "HTTP GET /redfish/v1/..."
BMC-->>Client : "JSON响应"
Client-->>GPUCollector : "解析后的设备对象"
GPUCollector->>Model : "映射为统一数据模型"
Model-->>GPUCollector : "序列化结果"
GPUCollector-->>Scheduler : "上报指标数据"
```

图表来源
- [main.go](file://main.go)
- [pkg/collector/collector.go](file://pkg/collector/collector.go)
- [pkg/collector/gpu.go](file://pkg/collector/gpu.go)
- [pkg/client/redfish.go](file://pkg/client/redfish.go)
- [pkg/model/model.go](file://pkg/model/model.go)

## 详细组件分析

### Redfish 客户端（pkg/client/redfish.go）
- 职责
  - 维护与 BMC Redfish 的连接参数（地址、端口、凭据）
  - 封装 HTTP 请求与响应处理，包括鉴权、超时、重试
  - 提供设备资源查询接口（如系统、电源、热敏、GPU 相关路径）
- 关键流程
  - 建立会话与令牌管理
  - 发送 GET/POST 请求并解析 JSON
  - 错误码映射与重试策略
- 错误处理
  - 网络异常：指数退避重试
  - 鉴权失败：刷新令牌或返回明确错误
  - 资源不存在：降级或跳过该设备

章节来源
- [pkg/client/redfish.go](file://pkg/client/redfish.go)

### GPU 采集器（pkg/collector/gpu.go）
- 职责
  - 定时拉取 GPU 指标：利用率、显存使用、温度、功耗
  - 将 Redfish 响应转换为内部数据模型
  - 对数据进行有效性校验与单位换算
- 指标定义
  - 利用率：百分比值，范围 0–100
  - 显存使用：字节或 MB，区分已用/总量
  - 温度：摄氏度，带阈值上限
  - 功耗：瓦特，支持瞬时与平均值
- 多 GPU 策略
  - 遍历所有 GPU 设备，按索引或 UUID 聚合
  - 支持按厂商/型号分组统计
- 错误处理
  - 单个 GPU 采集失败不影响其他设备
  - 记录缺失字段并标记指标不可用

章节来源
- [pkg/collector/gpu.go](file://pkg/collector/gpu.go)

### 数据模型（pkg/model/model.go）
- 职责
  - 定义 GPU 指标的结构体与枚举
  - 提供序列化为 Prometheus 指标或 JSON 的工具函数
- 数据结构
  - GPU 指标：包含时间戳、设备标识、指标键值对
  - 元数据：厂商、型号、驱动版本、固件版本
- 序列化
  - 支持结构化日志与监控系统导出格式
  - 字段命名规范与单位标注

章节来源
- [pkg/model/model.go](file://pkg/model/model.go)

### 采集调度（pkg/collector/collector.go）
- 职责
  - 管理采集任务的生命周期（启动、停止、重启）
  - 控制并发度与资源限制
  - 汇总各采集器的错误与延迟统计
- 配置项
  - 全局采样间隔
  - 单任务最大运行时长
  - 错误重试次数与退避策略

章节来源
- [pkg/collector/collector.go](file://pkg/collector/collector.go)

#### 类图（代码级关系）
```mermaid
classDiagram
class RedfishClient {
+Connect()
+GetResource(path) Response
+RefreshToken()
+Close()
}
class GPUCollector {
+Start()
+Stop()
+Collect() []Metric
+MapToModel(raw) Model
}
class DataModel {
+Timestamp time
+DeviceID string
+Metrics map[string]float64
+Serialize() bytes
}
class CollectorScheduler {
+Schedule(interval)
+RunTask(task)
+HandleError(err)
}
GPUCollector --> RedfishClient : "调用"
GPUCollector --> DataModel : "生成"
CollectorScheduler --> GPUCollector : "调度"
```

图表来源
- [pkg/client/redfish.go](file://pkg/client/redfish.go)
- [pkg/collector/gpu.go](file://pkg/collector/gpu.go)
- [pkg/model/model.go](file://pkg/model/model.go)
- [pkg/collector/collector.go](file://pkg/collector/collector.go)

#### 序列号流程图（算法级）
```mermaid
flowchart TD
Start(["开始"]) --> Fetch["从Redfish获取GPU数据"]
Fetch --> Parse{"解析成功?"}
Parse --> |否| HandleErr["记录错误并跳过"]
Parse --> |是| Map["映射到数据模型"]
Map --> Validate{"字段有效?"}
Validate --> |否| MarkInvalid["标记指标不可用"]
Validate --> |是| Serialize["序列化输出"]
Serialize --> End(["结束"])
HandleErr --> End
MarkInvalid --> End
```

图表来源
- [pkg/collector/gpu.go](file://pkg/collector/gpu.go)
- [pkg/model/model.go](file://pkg/model/model.go)

## 依赖关系分析
- 组件耦合
  - GPU 采集器依赖 Redfish 客户端进行数据获取
  - 数据模型被采集器与输出层共同使用
  - 采集调度统一管理各采集器生命周期
- 外部依赖
  - BMC Redfish 服务提供标准 RESTful API
  - 网络稳定性影响采集成功率
- 潜在循环依赖
  - 当前设计无循环引用，职责清晰

```mermaid
graph LR
Scheduler["采集调度<br/>collector.go"] --> GPUCollector["GPU采集器<br/>gpu.go"]
GPUCollector --> Client["Redfish客户端<br/>redfish.go"]
GPUCollector --> Model["数据模型<br/>model.go"]
Client --> BMC["BMC Redfish服务"]
```

图表来源
- [pkg/collector/collector.go](file://pkg/collector/collector.go)
- [pkg/collector/gpu.go](file://pkg/collector/gpu.go)
- [pkg/client/redfish.go](file://pkg/client/redfish.go)
- [pkg/model/model.go](file://pkg/model/model.go)

章节来源
- [pkg/collector/collector.go](file://pkg/collector/collector.go)
- [pkg/collector/gpu.go](file://pkg/collector/gpu.go)
- [pkg/client/redfish.go](file://pkg/client/redfish.go)
- [pkg/model/model.go](file://pkg/model/model.go)

## 性能考虑
- 采样间隔
  - 建议默认 10–30 秒，根据负载调整
  - 高负载场景可适当延长间隔
- 并发控制
  - 限制同时运行的采集任务数
  - 避免对 Redfish 服务造成压力
- 缓存策略
  - 对不频繁变化的元数据（如型号、驱动）进行缓存
  - 指标数据实时计算，避免中间态缓存
- 错误重试
  - 指数退避与最大重试次数限制
  - 快速失败与降级策略

[本节为通用指导，无需特定文件来源]

## 故障排查指南
- 常见问题
  - Redfish 连接失败：检查网络连通性与凭据
  - 指标缺失：确认设备是否支持相应属性
  - 数据异常：验证单位换算与阈值范围
- 诊断步骤
  - 启用详细日志，记录请求与响应
  - 单独测试 Redfish 接口可用性
  - 逐步禁用采集器定位问题源
- 告警规则
  - 温度超过阈值持续 N 分钟
  - 功耗异常波动超过基线
  - 显存使用率长期高于 90%

章节来源
- [pkg/client/redfish.go](file://pkg/client/redfish.go)
- [pkg/collector/gpu.go](file://pkg/collector/gpu.go)

## 结论
URO BMC 的 GPU 监控功能通过标准化的 Redfish 接口实现了可靠的硬件状态采集。其分层架构确保了高内聚低耦合，数据模型统一了指标表示，采集调度提供了稳定的执行框架。通过合理的配置与优化策略，可在多 GPU 环境中实现高效、准确的监控。

[本节为总结性内容，无需特定文件来源]

## 附录
- API 调用示例
  - 获取 GPU 列表：GET /redfish/v1/Systems/.../PCIeDevices/GPU
  - 获取 GPU 详情：GET /redfish/v1/Chassis/.../PCIeDevices/{id}
  - 获取传感器数据：GET /redfish/v1/Chassis/.../Sensors
- 配置选项
  - 采样间隔：collector.gpu.interval
  - 重试次数：client.redfish.retry.max
  - 超时设置：client.redfish.timeout.seconds
- 最佳实践
  - 定期更新固件以支持最新 Redfish 属性
  - 监控 BMC 自身健康状态
  - 结合业务负载进行动态调优

[本节为补充信息，无需特定文件来源]