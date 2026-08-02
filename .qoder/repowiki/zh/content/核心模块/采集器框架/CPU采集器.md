# CPU采集器

<cite>
**本文引用的文件**   
- [main.go](file://main.go)
- [go.mod](file://go.mod)
- [pkg/client/redfish.go](file://pkg/client/redfish.go)
- [pkg/collector/collector.go](file://pkg/collector/collector.go)
- [pkg/collector/cpu.go](file://pkg/collector/cpu.go)
- [pkg/model/model.go](file://pkg/model/model.go)
</cite>

## 目录
1. [简介](#简介)
2. [项目结构](#项目结构)
3. [核心组件](#核心组件)
4. [架构总览](#架构总览)
5. [详细组件分析](#详细组件分析)
6. [依赖关系分析](#依赖关系分析)
7. [性能考量](#性能考量)
8. [故障排除指南](#故障排除指南)
9. [结论](#结论)
10. [附录](#附录)

## 简介
本文件面向URO BMC项目的CPU采集器，系统性阐述CPU监控数据的采集逻辑与实现细节。内容覆盖：
- CPU温度、使用率、频率、功耗等关键指标的获取方法
- Redfish协议中CPU相关API的调用方式与数据解析流程
- 多核监控、负载均衡统计与性能指标计算
- 数据采集流程示例、异常处理与性能优化技巧
- 缓存策略、采样频率配置与告警阈值设置
- 常见问题排查与解决方案

## 项目结构
本项目采用分层模块化设计，围绕BMC的Redfish接口进行数据采集与输出：
- pkg/client: Redfish客户端封装，负责HTTP请求、鉴权、重试与错误处理
- pkg/collector: 采集器集合，包含系统、传感器、固件、GPU、存储以及CPU采集模块
- pkg/model: 数据模型定义，统一各采集器的数据结构
- main.go: 应用入口，初始化配置、启动采集任务与输出服务
- go.mod: 依赖声明与版本管理

```mermaid
graph TB
A["main.go<br/>应用入口"] --> B["pkg/collector/collector.go<br/>采集器编排"]
B --> C["pkg/collector/cpu.go<br/>CPU采集器"]
B --> D["pkg/collector/sensor.go<br/>传感器采集器"]
B --> E["pkg/collector/system.go<br/>系统采集器"]
B --> F["pkg/collector/gpu.go<br/>GPU采集器"]
B --> G["pkg/collector/storage.go<br/>存储采集器"]
B --> H["pkg/collector/firmware.go<br/>固件采集器"]
C --> I["pkg/client/redfish.go<br/>Redfish客户端"]
C --> J["pkg/model/model.go<br/>数据模型"]
D --> I
E --> I
F --> I
G --> I
H --> I
```

**图表来源** 
- [main.go](file://main.go)
- [pkg/collector/collector.go](file://pkg/collector/collector.go)
- [pkg/collector/cpu.go](file://pkg/collector/cpu.go)
- [pkg/client/redfish.go](file://pkg/client/redfish.go)
- [pkg/model/model.go](file://pkg/model/model.go)

**章节来源**
- [main.go](file://main.go)
- [go.mod](file://go.mod)

## 核心组件
- Redfish客户端（pkg/client/redfish.go）
  - 职责：封装BMC的Redfish API访问，包括鉴权、超时、重试、分页与错误处理
  - 关键点：统一错误类型、连接池与并发安全、响应体反序列化为结构化模型
- 采集器框架（pkg/collector/collector.go）
  - 职责：调度各采集器执行周期任务，聚合结果并输出
  - 关键点：可配置的采样间隔、并发控制、指标聚合与上报
- CPU采集器（pkg/collector/cpu.go）
  - 职责：通过Redfish获取CPU相关指标，包括温度、使用率、频率、功耗、多核状态等
  - 关键点：按处理器实例与核心维度解析数据，计算负载与性能指标，维护缓存与阈值告警
- 数据模型（pkg/model/model.go）
  - 职责：定义统一的指标结构，如CPU指标、传感器值、系统信息等
  - 关键点：字段命名规范、单位约定、时间戳与版本兼容

**章节来源**
- [pkg/client/redfish.go](file://pkg/client/redfish.go)
- [pkg/collector/collector.go](file://pkg/collector/collector.go)
- [pkg/collector/cpu.go](file://pkg/collector/cpu.go)
- [pkg/model/model.go](file://pkg/model/model.go)

## 架构总览
整体采集流程如下：
- 应用入口初始化配置与采集器
- 采集器框架按周期触发CPU采集器
- CPU采集器调用Redfish客户端获取处理器与传感器数据
- 数据经模型映射后，进行多核聚合、负载计算与阈值判断
- 最终输出到监控系统或日志

```mermaid
sequenceDiagram
participant Main as "主程序"
participant Collector as "采集器框架"
participant CPU as "CPU采集器"
participant RF as "Redfish客户端"
participant Model as "数据模型"
Main->>Collector : 初始化并启动周期任务
loop 每个采样周期
Collector->>CPU : 执行采集
CPU->>RF : 请求处理器信息(如/Systems/*/Processors)
RF-->>CPU : 返回处理器列表与属性
CPU->>RF : 请求传感器/热力学(如/Sensors, /Thermal)
RF-->>CPU : 返回温度/功耗等读数
CPU->>Model : 映射为CPU指标结构
CPU->>CPU : 多核聚合/负载计算/阈值判断
CPU-->>Collector : 返回指标结果
Collector-->>Main : 汇总并输出
end
```

**图表来源** 
- [pkg/collector/collector.go](file://pkg/collector/collector.go)
- [pkg/collector/cpu.go](file://pkg/collector/cpu.go)
- [pkg/client/redfish.go](file://pkg/client/redfish.go)
- [pkg/model/model.go](file://pkg/model/model.go)

## 详细组件分析

### Redfish客户端（pkg/client/redfish.go）
- 功能要点
  - 建立与BMC的连接，支持用户名/密码或令牌鉴权
  - 提供通用GET/POST等方法，封装URL拼接、Header设置与错误码处理
  - 支持分页查询与批量请求，减少网络往返
  - 对常见错误（认证失败、超时、资源不存在）进行分类与重试策略
- 与CPU采集的关系
  - 提供处理器、传感器、热力学等资源的读取接口
  - 将JSON响应反序列化为结构化对象，供上层解析

```mermaid
classDiagram
class RedfishClient {
+Connect() error
+Get(path) Response
+Post(path, body) Response
+HandleError(resp) error
+RetryPolicy() RetryConfig
}
class Response {
+StatusCode int
+Body map[string]interface{}
+Headers map[string]string
}
class RetryConfig {
+MaxAttempts int
+BackoffMs int
+TimeoutMs int
}
RedfishClient --> Response : "返回"
RedfishClient --> RetryConfig : "使用"
```

**图表来源** 
- [pkg/client/redfish.go](file://pkg/client/redfish.go)

**章节来源**
- [pkg/client/redfish.go](file://pkg/client/redfish.go)

### 采集器框架（pkg/collector/collector.go）
- 功能要点
  - 管理多个采集器的生命周期与调度
  - 支持并发执行与限流，避免对BMC造成压力
  - 聚合各采集器结果，统一格式输出
- 与CPU采集的关系
  - 周期性触发CPU采集器，收集指标并合并
  - 提供全局配置项（采样间隔、超时、重试次数）

```mermaid
flowchart TD
Start(["启动"]) --> Init["初始化采集器框架"]
Init --> Schedule["配置采样间隔与并发限制"]
Schedule --> Loop{"是否到达采样点?"}
Loop --> |否| Wait["等待下一周期"]
Loop --> |是| RunCPU["运行CPU采集器"]
RunCPU --> Aggregate["聚合指标结果"]
Aggregate --> Output["输出到目标系统"]
Output --> Loop
```

**图表来源** 
- [pkg/collector/collector.go](file://pkg/collector/collector.go)

**章节来源**
- [pkg/collector/collector.go](file://pkg/collector/collector.go)

### CPU采集器（pkg/collector/cpu.go）
- 功能要点
  - 通过Redfish获取处理器实例列表与属性（型号、线程数、当前频率、最大频率、功耗限额等）
  - 从传感器与热力学端点获取温度、功耗等实时读数
  - 按核心维度解析使用率与负载，计算多核平均与峰值
  - 维护指标缓存，降低重复请求与解析开销
  - 基于阈值进行告警判定（温度过高、功耗超限、频率异常等）
- 数据处理流程

```mermaid
flowchart TD
Entry(["进入采集"]) --> FetchProc["获取处理器列表"]
FetchProc --> ForEachProc{"遍历处理器"}
ForEachProc --> |是| FetchSensors["获取传感器/热力学数据"]
ForEachSensors --> ParseCore["按核心解析使用率/频率"]
ParseCore --> ComputeLoad["计算负载与性能指标"]
ComputeLoad --> CacheUpdate["更新缓存"]
CacheUpdate --> ThresholdCheck{"阈值检查"}
ThresholdCheck --> |触发| Alert["生成告警事件"]
ThresholdCheck --> |未触发| NextProc["下一个处理器"]
NextProc --> ForEachProc
ForEachProc --> |否| Merge["合并结果"]
Merge --> Exit(["返回指标"])
```

**图表来源** 
- [pkg/collector/cpu.go](file://pkg/collector/cpu.go)

**章节来源**
- [pkg/collector/cpu.go](file://pkg/collector/cpu.go)

### 数据模型（pkg/model/model.go）
- 功能要点
  - 定义CPU指标结构（温度、使用率、频率、功耗、核心状态等）
  - 统一单位与时间戳，确保跨采集器一致性
  - 提供序列化/反序列化方法，便于输出与存储

```mermaid
classDiagram
class CPUMetric {
+Timestamp time.Time
+ProcessorID string
+CoreCount int
+Temperature float64
+UsagePercent float64
+CurrentFreqMHz float64
+MaxFreqMHz float64
+PowerWatts float64
+LoadAvg float64
+Alerts []string
}
class SensorReading {
+SensorID string
+Value float64
+Unit string
+Status string
}
CPUMetric --> SensorReading : "包含"
```

**图表来源** 
- [pkg/model/model.go](file://pkg/model/model.go)

**章节来源**
- [pkg/model/model.go](file://pkg/model/model.go)

## 依赖关系分析
- 模块耦合
  - CPU采集器依赖Redfish客户端进行数据获取
  - 所有采集器共享数据模型，保证结构一致
  - 采集器框架协调各采集器执行顺序与并发度
- 外部依赖
  - BMC的Redfish API（处理器、传感器、热力学等端点）
  - 标准库的网络、JSON、时间处理

```mermaid
graph LR
CPU["CPU采集器"] --> RF["Redfish客户端"]
CPU --> Model["数据模型"]
Collector["采集器框架"] --> CPU
Collector --> OtherCollectors["其他采集器"]
OtherCollectors --> RF
OtherCollectors --> Model
```

**图表来源** 
- [pkg/collector/cpu.go](file://pkg/collector/cpu.go)
- [pkg/client/redfish.go](file://pkg/client/redfish.go)
- [pkg/model/model.go](file://pkg/model/model.go)
- [pkg/collector/collector.go](file://pkg/collector/collector.go)

**章节来源**
- [pkg/collector/cpu.go](file://pkg/collector/cpu.go)
- [pkg/client/redfish.go](file://pkg/client/redfish.go)
- [pkg/model/model.go](file://pkg/model/model.go)
- [pkg/collector/collector.go](file://pkg/collector/collector.go)

## 性能考量
- 采样频率配置
  - 根据BMC能力与网络状况调整采样间隔，避免频繁请求导致拥塞
  - 建议默认间隔为5-15秒，高负载场景可适当延长
- 缓存策略
  - 对处理器元数据（型号、核心数、频率范围）进行短期缓存，减少重复解析
  - 传感器读数可按核心维度缓存最近一次有效值，用于插值与平滑
- 并发与限流
  - 限制并发请求数量，避免同时访问过多端点
  - 对慢响应端点进行超时与重试，提升稳定性
- 指标计算优化
  - 使用增量计算负载与平均值，避免全量重算
  - 对高频指标（温度、功耗）进行滑动窗口平滑，降低抖动

[本节为通用指导，不直接分析具体文件]

## 故障排除指南
- 常见问题
  - 无法连接BMC：检查网络连通性、端口与防火墙规则
  - 认证失败：确认用户名/密码或令牌有效性，检查权限
  - 数据缺失：确认Redfish端点可用性与版本兼容性
  - 指标异常：检查传感器校准与物理环境（散热、供电）
- 诊断步骤
  - 启用详细日志，记录请求与响应
  - 单独测试Redfish端点，验证返回结构与字段
  - 逐步缩小问题范围（网络、鉴权、解析、计算）
- 恢复措施
  - 重启采集器或刷新连接
  - 更新BMC固件以修复已知问题
  - 调整采样频率与超时参数

**章节来源**
- [pkg/client/redfish.go](file://pkg/client/redfish.go)
- [pkg/collector/cpu.go](file://pkg/collector/cpu.go)

## 结论
本文件系统化阐述了URO BMC项目中CPU采集器的设计与实现，涵盖数据采集、解析、聚合、缓存与告警等关键环节。通过合理的架构与优化策略，能够稳定高效地获取CPU温度、使用率、频率、功耗等指标，并为运维决策提供可靠依据。

[本节为总结性内容，不直接分析具体文件]

## 附录
- Redfish常用端点参考
  - 处理器信息：/Systems/{SystemId}/Processors
  - 传感器读数：/Sensors
  - 热力学信息：/Thermal
- 指标单位约定
  - 温度：摄氏度（℃）
  - 使用率：百分比（%）
  - 频率：兆赫兹（MHz）
  - 功耗：瓦特（W）
- 告警阈值建议
  - 温度：≥85℃触发警告，≥95℃触发严重
  - 功耗：接近上限的80%预警，达到上限告警
  - 频率：低于最低工作频率持续一定时间告警

[本节为补充信息，不直接分析具体文件]