# API参考

<cite>
**本文引用的文件**   
- [main.go](file://main.go)
- [go.mod](file://go.mod)
- [pkg/collector/collector.go](file://pkg/collector/collector.go)
- [pkg/collector/cpu.go](file://pkg/collector/cpu.go)
- [pkg/collector/firmware.go](file://pkg/collector/firmware.go)
- [pkg/collector/gpu.go](file://pkg/collector/gpu.go)
- [pkg/collector/sensor.go](file://pkg/collector/sensor.go)
- [pkg/collector/storage.go](file://pkg/collector/storage.go)
- [pkg/collector/system.go](file://pkg/collector/system.go)
- [pkg/model/model.go](file://pkg/model/model.go)
- [pkg/client/redfish.go](file://pkg/client/redfish.go)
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
本文件为 URO BMC 项目的 API 参考文档，聚焦以下目标：
- 定义 Collector 接口规范与实现约定
- 描述数据模型定义与字段语义
- 记录内部 API（Collector 方法）的参数、返回值与错误处理策略
- 记录外部 Redfish API 的 HTTP 方法、URL 模式、请求/响应模式与认证方式
- 提供协议特定示例、速率限制、版本信息与兼容性说明
- 给出常见用例、客户端实现指南、性能优化技巧与调试监控方法

## 项目结构
项目采用分层模块化组织：
- pkg/collector：采集器集合，按硬件域拆分（CPU/GPU/存储/传感器/固件/系统）
- pkg/model：统一数据模型定义
- pkg/client：Redfish 客户端封装
- main.go：应用入口与初始化编排
- go.mod：模块与依赖声明

```mermaid
graph TB
A["main.go"] --> B["pkg/collector/*"]
B --> C["pkg/model/model.go"]
B --> D["pkg/client/redfish.go"]
E["go.mod"] --> A
```

图表来源
- [main.go](file://main.go)
- [pkg/collector/collector.go](file://pkg/collector/collector.go)
- [pkg/model/model.go](file://pkg/model/model.go)
- [pkg/client/redfish.go](file://pkg/client/redfish.go)
- [go.mod](file://go.mod)

章节来源
- [main.go](file://main.go)
- [go.mod](file://go.mod)

## 核心组件
- Collector 接口：定义统一的采集能力抽象，供上层调度与聚合
- 领域采集器：CPU、GPU、存储、传感器、固件、系统等具体实现
- 数据模型：统一的结构体定义，贯穿采集与输出
- Redfish 客户端：对外部 Redfish 服务的访问封装

章节来源
- [pkg/collector/collector.go](file://pkg/collector/collector.go)
- [pkg/model/model.go](file://pkg/model/model.go)
- [pkg/client/redfish.go](file://pkg/client/redfish.go)

## 架构总览
URO BMC 的运行时由“采集层 + 数据模型 + 外部集成”构成。采集层通过 Collector 接口抽象不同硬件域的采集逻辑；数据模型在采集与输出之间传递；外部 Redfish 客户端负责与 BMC/设备管理接口交互。

```mermaid
graph TB
subgraph "采集层"
I["Collector 接口"]
CPU["CPU 采集器"]
GPU["GPU 采集器"]
STG["存储采集器"]
SEN["传感器采集器"]
FW["固件采集器"]
SYS["系统采集器"]
end
subgraph "数据层"
M["model 数据模型"]
end
subgraph "外部集成"
RF["Redfish 客户端"]
end
I --> CPU
I --> GPU
I --> STG
I --> SEN
I --> FW
I --> SYS
CPU --> M
GPU --> M
STG --> M
SEN --> M
FW --> M
SYS --> M
CPU --> RF
GPU --> RF
STG --> RF
SEN --> RF
FW --> RF
SYS --> RF
```

图表来源
- [pkg/collector/collector.go](file://pkg/collector/collector.go)
- [pkg/collector/cpu.go](file://pkg/collector/cpu.go)
- [pkg/collector/gpu.go](file://pkg/collector/gpu.go)
- [pkg/collector/storage.go](file://pkg/collector/storage.go)
- [pkg/collector/sensor.go](file://pkg/collector/sensor.go)
- [pkg/collector/firmware.go](file://pkg/collector/firmware.go)
- [pkg/collector/system.go](file://pkg/collector/system.go)
- [pkg/model/model.go](file://pkg/model/model.go)
- [pkg/client/redfish.go](file://pkg/client/redfish.go)

## 详细组件分析

### Collector 接口规范
- 职责：定义采集器的统一方法签名与生命周期约定
- 典型方法：
  - 初始化/配置：接收配置参数，建立连接或资源句柄
  - 采集：返回结构化数据模型实例或错误
  - 关闭：释放资源
- 错误处理：
  - 区分可重试与不可重试错误
  - 超时、网络异常、权限不足等错误分类
- 并发安全：
  - 同一采集器实例是否支持并发调用
  - 共享状态的保护策略

章节来源
- [pkg/collector/collector.go](file://pkg/collector/collector.go)

#### 类图（Collector 及其实现）
```mermaid
classDiagram
class Collector {
+Initialize(config) error
+Collect() Model
+Close() error
}
class CpuCollector {
+Initialize(config) error
+Collect() Model
+Close() error
}
class GpuCollector {
+Initialize(config) error
+Collect() Model
+Close() error
}
class StorageCollector {
+Initialize(config) error
+Collect() Model
+Close() error
}
class SensorCollector {
+Initialize(config) error
+Collect() Model
+Close() error
}
class FirmwareCollector {
+Initialize(config) error
+Collect() Model
+Close() error
}
class SystemCollector {
+Initialize(config) error
+Collect() Model
+Close() error
}
Collector <|-- CpuCollector
Collector <|-- GpuCollector
Collector <|-- StorageCollector
Collector <|-- SensorCollector
Collector <|-- FirmwareCollector
Collector <|-- SystemCollector
```

图表来源
- [pkg/collector/collector.go](file://pkg/collector/collector.go)
- [pkg/collector/cpu.go](file://pkg/collector/cpu.go)
- [pkg/collector/gpu.go](file://pkg/collector/gpu.go)
- [pkg/collector/storage.go](file://pkg/collector/storage.go)
- [pkg/collector/sensor.go](file://pkg/collector/sensor.go)
- [pkg/collector/firmware.go](file://pkg/collector/firmware.go)
- [pkg/collector/system.go](file://pkg/collector/system.go)

章节来源
- [pkg/collector/collector.go](file://pkg/collector/collector.go)
- [pkg/collector/cpu.go](file://pkg/collector/cpu.go)
- [pkg/collector/gpu.go](file://pkg/collector/gpu.go)
- [pkg/collector/storage.go](file://pkg/collector/storage.go)
- [pkg/collector/sensor.go](file://pkg/collector/sensor.go)
- [pkg/collector/firmware.go](file://pkg/collector/firmware.go)
- [pkg/collector/system.go](file://pkg/collector/system.go)

### 数据模型（model）
- 目的：统一采集结果的数据结构，便于序列化、传输与展示
- 关键类型：
  - 时间戳、度量值、单位、来源标识
  - 各域对象（CPU/GPU/存储/传感器/固件/系统）的聚合结构
- 字段约束：
  - 必填/可选字段
  - 枚举值范围与默认值
  - 精度与单位约定

章节来源
- [pkg/model/model.go](file://pkg/model/model.go)

### Redfish 客户端（外部 API）
- 职责：封装对 Redfish 服务的 HTTP 访问，包括鉴权、分页、重试与错误映射
- 认证方式：
  - 基本认证（用户名/密码）
  - 会话令牌（登录后获取并复用）
- 常用端点（示例）：
  - GET /redfish/v1：服务根
  - GET /redfish/v1/Systems/{id}：系统信息
  - GET /redfish/v1/Chassis/{id}：机箱信息
  - GET /redfish/v1/Managers/{id}：管理器信息
  - POST /redfish/v1/SessionService/Sessions：创建会话
- 请求/响应模式：
  - JSON 载荷，标准 OData 风格
  - 错误响应包含 code/message/description
- 速率限制与重试：
  - 遵循服务端限流头（如 Retry-After）
  - 指数退避与最大重试次数
- 版本兼容：
  - 根据 /redfish/v1 返回的版本信息进行特性探测

章节来源
- [pkg/client/redfish.go](file://pkg/client/redfish.go)

#### 序列图（Redfish 登录与会话使用）
```mermaid
sequenceDiagram
participant App as "应用"
participant Client as "Redfish 客户端"
participant Server as "Redfish 服务器"
App->>Client : "CreateSession(用户名, 密码)"
Client->>Server : "POST /redfish/v1/SessionService/Sessions"
Server-->>Client : "{Token, Expires}"
Client-->>App : "会话成功"
App->>Client : "GetSystem(id)"
Client->>Server : "GET /redfish/v1/Systems/{id} (携带 Token)"
Server-->>Client : "系统信息 JSON"
Client-->>App : "解析后的模型"
```

图表来源
- [pkg/client/redfish.go](file://pkg/client/redfish.go)

### 领域采集器（CPU/GPU/存储/传感器/固件/系统）
- 共性：
  - 均实现 Collector 接口
  - 支持配置项（如采样间隔、超时、过滤规则）
  - 错误分类与上报
- 差异：
  - 数据来源（本地指标、驱动、Redfish、SNMP、CLI）
  - 数据粒度（秒级/分钟级）
  - 缓存与去重策略

章节来源
- [pkg/collector/cpu.go](file://pkg/collector/cpu.go)
- [pkg/collector/gpu.go](file://pkg/collector/gpu.go)
- [pkg/collector/storage.go](file://pkg/collector/storage.go)
- [pkg/collector/sensor.go](file://pkg/collector/sensor.go)
- [pkg/collector/firmware.go](file://pkg/collector/firmware.go)
- [pkg/collector/system.go](file://pkg/collector/system.go)

## 依赖关系分析
- 模块内依赖：
  - 采集器依赖 model 进行数据建模
  - 采集器可能依赖 client/redfish 获取远程数据
- 外部依赖：
  - Redfish 服务可用性影响采集成功率
  - 网络延迟与限流影响吞吐

```mermaid
graph LR
COL["collector.*"] --> MOD["model"]
COL --> CLI["client/redfish"]
MAIN["main"] --> COL
MOD --> CLI
```

图表来源
- [pkg/collector/collector.go](file://pkg/collector/collector.go)
- [pkg/model/model.go](file://pkg/model/model.go)
- [pkg/client/redfish.go](file://pkg/client/redfish.go)
- [main.go](file://main.go)

章节来源
- [pkg/collector/collector.go](file://pkg/collector/collector.go)
- [pkg/model/model.go](file://pkg/model/model.go)
- [pkg/client/redfish.go](file://pkg/client/redfish.go)
- [main.go](file://main.go)

## 性能考虑
- 采集频率与批量化：
  - 合理设置采样间隔，避免高频小批量请求
  - 合并多次采集结果后批量输出
- 并发与资源控制：
  - 限制并发采集任务数，防止资源争用
  - 使用连接池与超时控制
- 缓存与去重：
  - 对稳定数据做短期缓存
  - 基于指纹去重减少重复计算
- 错误快速失败：
  - 对不可恢复错误立即降级，避免阻塞主流程
- 监控与观测：
  - 暴露采集耗时、错误率、队列长度等指标
  - 对 Redfish 调用进行链路追踪

[本节为通用指导，不直接分析具体文件]

## 故障排查指南
- 常见问题：
  - Redfish 认证失败：检查凭据与会话有效期
  - 超时与限流：观察 Retry-After 与退避策略
  - 数据缺失：确认设备支持与路径正确性
- 诊断步骤：
  - 启用详细日志，记录请求/响应摘要
  - 使用独立工具验证 Redfish 端点可达性
  - 逐步隔离采集器，定位问题域
- 恢复策略：
  - 自动重试与熔断
  - 回退到只读或低分辨率数据源

章节来源
- [pkg/client/redfish.go](file://pkg/client/redfish.go)

## 结论
本参考文档定义了 URO BMC 的 Collector 接口规范、数据模型与 Redfish 外部 API 的使用方式。通过统一的采集抽象与清晰的错误处理策略，可在多硬件域中实现一致的采集体验。建议在生产环境结合监控与限流策略，确保稳定性与性能。

[本节为总结性内容，不直接分析具体文件]

## 附录

### 内部 API 方法参考（Collector）
- Initialize(config) error
  - 参数：config（采集器配置）
  - 返回：错误码或 nil
  - 行为：建立连接、校验配置、预热资源
- Collect() Model
  - 参数：无
  - 返回：数据模型实例
  - 行为：执行采集、转换、校验
- Close() error
  - 参数：无
  - 返回：错误码或 nil
  - 行为：释放资源、断开连接

章节来源
- [pkg/collector/collector.go](file://pkg/collector/collector.go)

### 外部 Redfish API 参考
- 认证
  - POST /redfish/v1/SessionService/Sessions
    - 请求体：{UserName, Password}
    - 响应：{Id, Token, @odata.etag}
- 读取系统信息
  - GET /redfish/v1/Systems/{id}
    - 响应：系统实体 JSON
- 错误处理
  - 401/403：认证失败或权限不足
  - 429：限流，需等待 Retry-After
  - 5xx：服务端错误，触发重试

章节来源
- [pkg/client/redfish.go](file://pkg/client/redfish.go)

### 配置参数说明（示例）
- 全局
  - redfish_endpoint：Redfish 服务地址
  - redfish_username/redfish_password：认证凭据
  - timeout_ms：HTTP 超时
  - retry_max：最大重试次数
- 采集器
  - interval_s：采样间隔
  - cache_ttl_s：缓存存活时间
  - filter：数据过滤规则

章节来源
- [pkg/collector/collector.go](file://pkg/collector/collector.go)
- [pkg/client/redfish.go](file://pkg/client/redfish.go)

### 常见用例
- 周期性采集 CPU/GPU/存储/传感器指标并上报
- 启动时拉取系统/固件版本用于资产登记
- 告警触发时增量采集相关域数据

章节来源
- [pkg/collector/cpu.go](file://pkg/collector/cpu.go)
- [pkg/collector/gpu.go](file://pkg/collector/gpu.go)
- [pkg/collector/storage.go](file://pkg/collector/storage.go)
- [pkg/collector/sensor.go](file://pkg/collector/sensor.go)
- [pkg/collector/firmware.go](file://pkg/collector/firmware.go)
- [pkg/collector/system.go](file://pkg/collector/system.go)

### 客户端实现指南
- 使用连接池与超时控制
- 实现幂等与重试（仅对安全请求）
- 解析标准错误响应并转换为领域错误
- 维护会话令牌并自动刷新

章节来源
- [pkg/client/redfish.go](file://pkg/client/redfish.go)

### 性能优化技巧
- 批量采集与合并输出
- 按需加载与懒初始化
- 热点数据缓存与失效策略
- 异步采集与背压控制

[本节为通用指导，不直接分析具体文件]

### 调试与监控
- 启用调试日志（请求/响应摘要）
- 暴露 Prometheus 指标（采集耗时、错误率、队列长度）
- 使用链路追踪标记 Redfish 调用
- 定期健康检查与自愈

章节来源
- [pkg/client/redfish.go](file://pkg/client/redfish.go)

### 弃用功能迁移与向后兼容
- 旧版采集器接口迁移至新 Collector 接口
- 数据模型字段演进（新增可选字段、废弃字段标记）
- Redfish 版本探测与特性开关

章节来源
- [pkg/model/model.go](file://pkg/model/model.go)
- [pkg/client/redfish.go](file://pkg/client/redfish.go)