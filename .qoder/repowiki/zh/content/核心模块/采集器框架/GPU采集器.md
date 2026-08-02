# GPU采集器

<cite>
**本文引用的文件**   
- [main.go](file://main.go)
- [collector.go](file://pkg/collector/collector.go)
- [gpu.go](file://pkg/collector/gpu.go)
- [model.go](file://pkg/model/model.go)
- [redfish.go](file://pkg/client/redfish.go)
- [go.mod](file://go.mod)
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
本文件面向URO BMC项目的GPU采集器，系统性说明GPU监控数据的采集逻辑与实现要点。内容覆盖：
- GPU关键指标：利用率、显存使用、温度、功耗等
- 多厂商支持：NVIDIA、AMD等的接口差异与数据标准化
- 多卡支持与CUDA状态监控、图形处理负载统计
- 数据采集流程、驱动兼容性处理与性能优化技巧
- 实时性要求、内存泄漏检测与异常恢复机制
- GPU特定问题诊断方法与调优建议

## 项目结构
本项目采用分层组织方式：
- pkg/collector：采集器模块，包含CPU、GPU、传感器、存储、固件、系统等多个采集器
- pkg/model：统一的数据模型定义
- pkg/client：外部客户端（如Redfish）用于硬件信息获取
- main.go：应用入口，负责初始化与调度

```mermaid
graph TB
A["main.go"] --> B["collector.go"]
B --> C["gpu.go"]
B --> D["cpu.go"]
B --> E["sensor.go"]
B --> F["storage.go"]
B --> G["firmware.go"]
B --> H["system.go"]
C --> I["model.go"]
B --> J["redfish.go"]
```

图表来源
- [main.go:1-200](file://main.go#L1-L200)
- [collector.go:1-200](file://pkg/collector/collector.go#L1-L200)
- [gpu.go:1-200](file://pkg/collector/gpu.go#L1-L200)
- [model.go:1-200](file://pkg/model/model.go#L1-L200)
- [redfish.go:1-200](file://pkg/client/redfish.go#L1-L200)

章节来源
- [main.go:1-200](file://main.go#L1-L200)
- [collector.go:1-200](file://pkg/collector/collector.go#L1-L200)
- [model.go:1-200](file://pkg/model/model.go#L1-L200)
- [redfish.go:1-200](file://pkg/client/redfish.go#L1-L200)
- [go.mod:1-200](file://go.mod#L1-L200)

## 核心组件
- GPU采集器（pkg/collector/gpu.go）：负责探测GPU设备、读取指标、标准化输出
- 采集器框架（pkg/collector/collector.go）：统一的采集生命周期管理、调度与错误处理
- 数据模型（pkg/model/model.go）：统一的GPU指标数据结构
- Redfish客户端（pkg/client/redfish.go）：通过Redfish协议获取硬件能力与状态
- 主程序（main.go）：启动采集任务、配置参数、输出结果

章节来源
- [gpu.go:1-200](file://pkg/collector/gpu.go#L1-L200)
- [collector.go:1-200](file://pkg/collector/collector.go#L1-L200)
- [model.go:1-200](file://pkg/model/model.go#L1-L200)
- [redfish.go:1-200](file://pkg/client/redfish.go#L1-L200)
- [main.go:1-200](file://main.go#L1-L200)

## 架构总览
GPU采集器整体架构如下：
- 主程序初始化并注册各采集器
- 采集器框架按周期调度GPU采集器
- GPU采集器根据厂商特性选择对应SDK或命令工具
- 原始数据经标准化后写入统一模型
- 可选通过Redfish进行补充信息采集

```mermaid
sequenceDiagram
participant Main as "主程序"
participant Collector as "采集器框架"
participant GPUCollector as "GPU采集器"
participant SDK as "厂商SDK/命令"
participant Model as "数据模型"
participant Redfish as "Redfish客户端"
Main->>Collector : 初始化并启动调度
Collector->>GPUCollector : 周期性调用采集
GPUCollector->>SDK : 查询GPU指标(利用率/显存/温度/功耗)
SDK-->>GPUCollector : 返回原始数据
GPUCollector->>Model : 标准化为统一结构
GPUCollector->>Redfish : 可选获取硬件能力/状态
Redfish-->>GPUCollector : 返回补充信息
GPUCollector-->>Collector : 输出标准化指标
Collector-->>Main : 汇总与上报
```

图表来源
- [main.go:1-200](file://main.go#L1-L200)
- [collector.go:1-200](file://pkg/collector/collector.go#L1-L200)
- [gpu.go:1-200](file://pkg/collector/gpu.go#L1-L200)
- [model.go:1-200](file://pkg/model/model.go#L1-L200)
- [redfish.go:1-200](file://pkg/client/redfish.go#L1-L200)

## 详细组件分析

### GPU采集器（pkg/collector/gpu.go）
- 功能职责
  - 设备发现：枚举本地GPU设备，识别厂商类型（NVIDIA、AMD等）
  - 指标采集：读取GPU利用率、显存使用、温度、功耗、时钟频率、ECC状态、CUDA上下文等
  - 标准化处理：将不同厂商的原始数据映射到统一模型字段
  - 多卡支持：并发或串行遍历所有GPU实例，聚合指标
  - 异常处理：捕获驱动不可用、权限不足、超时等错误并降级
- 关键流程
  - 初始化阶段：加载厂商适配层，校验可用性与版本
  - 采集阶段：按周期执行指标读取，合并缓存与增量更新
  - 输出阶段：生成统一结构体，附带时间戳与设备标识
- 性能优化
  - 批量查询减少系统调用次数
  - 合理设置采样间隔，避免高频阻塞
  - 使用缓冲与池化降低GC压力
- 兼容性与扩展
  - 抽象厂商接口，新增厂商只需实现适配器
  - 通过配置开关启用/禁用特定采集项

```mermaid
flowchart TD
Start(["开始"]) --> Init["初始化厂商适配层"]
Init --> Detect{"是否检测到GPU?"}
Detect --> |否| ErrNoGPU["记录无GPU错误并退出"]
Detect --> |是| Enumerate["枚举GPU设备"]
Enumerate --> ForEachGPU{"遍历每个GPU"}
ForEachGPU --> ReadMetrics["读取指标(利用率/显存/温度/功耗)"]
ReadMetrics --> Normalize["标准化为统一模型"]
Normalize --> OptionalRD["可选: 通过Redfish补充信息"]
OptionalRD --> Output["输出指标"]
Output --> NextCycle{"下一个采集周期?"}
NextCycle --> |是| ForEachGPU
NextCycle --> |否| End(["结束"])
```

图表来源
- [gpu.go:1-200](file://pkg/collector/gpu.go#L1-L200)

章节来源
- [gpu.go:1-200](file://pkg/collector/gpu.go#L1-L200)

### 采集器框架（pkg/collector/collector.go）
- 功能职责
  - 生命周期管理：启动、停止、重启采集任务
  - 调度策略：定时轮询、事件触发、优先级队列
  - 错误处理：重试、熔断、告警上报
  - 资源管理：goroutine池、上下文取消、优雅关闭
- 与GPU采集器的集成
  - 注册GPU采集器为独立任务
  - 统一错误收集与日志记录
  - 提供可配置的采样间隔与超时

章节来源
- [collector.go:1-200](file://pkg/collector/collector.go#L1-L200)

### 数据模型（pkg/model/model.go）
- 统一结构
  - GPU设备标识：厂商、型号、序列号、PCIe路径
  - 指标字段：利用率、显存总量/已用/空闲、温度、功耗、时钟、ECC、CUDA状态
  - 元数据：采集时间、采样间隔、健康状态、错误码
- 设计原则
  - 可扩展：新增指标不影响现有消费者
  - 强类型：确保序列化与传输一致性
  - 可验证：内置字段校验与默认值

章节来源
- [model.go:1-200](file://pkg/model/model.go#L1-L200)

### Redfish客户端（pkg/client/redfish.go）
- 功能职责
  - 连接BMC Redfish服务
  - 获取硬件能力、固件版本、电源与热管理策略
  - 辅助GPU能力描述（如支持的加速引擎、最大功耗限制）
- 使用场景
  - 在GPU采集前进行能力探测
  - 对不支持的功能进行降级处理

章节来源
- [redfish.go:1-200](file://pkg/client/redfish.go#L1-L200)

### 主程序（main.go）
- 功能职责
  - 解析配置（采集间隔、目标GPU、输出格式）
  - 初始化采集器框架与各采集器
  - 启动调度循环与信号处理
  - 输出结果（控制台、文件、网络）

章节来源
- [main.go:1-200](file://main.go#L1-L200)

## 依赖关系分析
- 内部依赖
  - gpu.go依赖model.go定义的结构体
  - collector.go协调多个采集器，包括gpu.go
  - redfish.go作为可选依赖，增强硬件信息
- 外部依赖
  - NVIDIA SDK/命令行工具（如nvidia-smi）
  - AMD ROCm/ROCmgr或amdgpu相关接口
  - 操作系统内核驱动与用户态库
- 耦合度与内聚性
  - 采集器框架与具体采集器解耦，通过接口约束
  - 数据模型集中管理，降低重复定义

```mermaid
graph LR
Main["main.go"] --> Coll["collector.go"]
Coll --> GPU["gpu.go"]
GPU --> Model["model.go"]
Coll --> RF["redfish.go"]
GPU --> ExtNVIDIA["NVIDIA SDK/CLI"]
GPU --> ExtAMD["AMD SDK/CLI"]
```

图表来源
- [main.go:1-200](file://main.go#L1-L200)
- [collector.go:1-200](file://pkg/collector/collector.go#L1-L200)
- [gpu.go:1-200](file://pkg/collector/gpu.go#L1-L200)
- [model.go:1-200](file://pkg/model/model.go#L1-L200)
- [redfish.go:1-200](file://pkg/client/redfish.go#L1-L200)

章节来源
- [collector.go:1-200](file://pkg/collector/collector.go#L1-L200)
- [gpu.go:1-200](file://pkg/collector/gpu.go#L1-L200)
- [model.go:1-200](file://pkg/model/model.go#L1-L200)
- [redfish.go:1-200](file://pkg/client/redfish.go#L1-L200)

## 性能考虑
- 采样间隔与实时性
  - 典型间隔：1-5秒；高负载场景可适当放宽至10秒
  - 关键指标（温度、功耗）可更高频，非关键指标可降低频率
- 并发与并行
  - 多卡采集可采用goroutine并发，但需控制并发度避免I/O竞争
  - 对同一设备的多次查询应合并或缓存
- 内存与GC
  - 复用缓冲区，避免频繁分配
  - 及时释放大对象，避免长生命周期引用
- 错误与降级
  - 驱动不可用时回退到上一轮缓存值
  - 超时与重试策略需防雪崩

[本节为通用指导，不直接分析具体文件]

## 故障排查指南
- 常见问题
  - 驱动未安装或版本过低：检查驱动状态与内核模块加载
  - 权限不足：确保运行用户具备访问GPU设备与工具的权限
  - 端口或BMC不可达：检查网络连通性与认证配置
  - 指标缺失或不一致：核对厂商SDK版本与采集器适配
- 诊断步骤
  - 查看采集器日志与错误码
  - 手动执行厂商命令验证可用性
  - 通过Redfish确认硬件能力与状态
  - 逐步禁用非关键指标定位瓶颈
- 恢复策略
  - 自动重试与指数退避
  - 动态切换备用采集源
  - 告警与人工介入阈值

章节来源
- [collector.go:1-200](file://pkg/collector/collector.go#L1-L200)
- [gpu.go:1-200](file://pkg/collector/gpu.go#L1-L200)
- [redfish.go:1-200](file://pkg/client/redfish.go#L1-L200)

## 结论
GPU采集器通过统一的采集框架与数据模型，实现对多厂商GPU指标的标准化采集。结合Redfish与厂商SDK，能够覆盖利用率、显存、温度、功耗等关键指标，并支持多卡与CUDA状态监控。通过合理的并发、缓存与错误处理策略，可在保证实时性的同时提升稳定性与性能。

[本节为总结，不直接分析具体文件]

## 附录
- 术语表
  - GPU：图形处理器
  - 利用率：GPU计算单元占用比例
  - 显存：GPU内存，用于存储纹理、模型权重等
  - 功耗：GPU瞬时功率消耗
  - Redfish：服务器管理标准接口
- 参考实现路径
  - 设备发现与枚举：[gpu.go](file://pkg/collector/gpu.go)
  - 指标标准化：[model.go](file://pkg/model/model.go)
  - 采集调度：[collector.go](file://pkg/collector/collector.go)
  - BMC能力查询：[redfish.go](file://pkg/client/redfish.go)
  - 应用入口：[main.go](file://main.go)

[本节为附录，不直接分析具体文件]