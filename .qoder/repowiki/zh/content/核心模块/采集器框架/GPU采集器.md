# GPU采集器

<cite>
**本文引用的文件**   
- [main.go](file://main.go)
- [collector.go](file://pkg/collector/collector.go)
- [gpu.go](file://pkg/collector/gpu.go)
- [memory.go](file://pkg/collector/memory.go)
- [model.go](file://pkg/model/model.go)
- [redfish.go](file://pkg/client/redfish.go)
- [go.mod](file://go.mod)
</cite>

## 更新摘要
**变更内容**   
- **重要架构调整**：移除了GPU模块中的嵌入式内存收集功能，将其迁移到专用的memory.go模块
- 保持了GPU特定的硬件信息收集功能（设备发现、型号识别、固件版本等）
- 优化了模块职责分离，提高代码可维护性和复用性
- 更新了相关依赖关系和架构图表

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
- GPU关键指标：设备信息、型号识别、序列号、固件版本等
- 多厂商支持：NVIDIA、AMD等的接口差异与数据标准化
- 多卡支持与PCIe设备枚举、HGX系统特殊处理
- 数据采集流程、驱动兼容性处理与性能优化技巧
- **模块化架构设计**：GPU与内存采集功能分离，职责清晰
- GPU特定问题诊断方法与调优建议

## 项目结构
本项目采用分层组织方式：
- pkg/collector：采集器模块，包含CPU、GPU、内存、传感器、存储、固件、系统等多个独立采集器
- pkg/model：统一的数据模型定义
- pkg/client：外部客户端（如Redfish）用于硬件信息获取
- main.go：应用入口，负责初始化与调度

```mermaid
graph TB
A["main.go"] --> B["collector.go"]
B --> C["gpu.go"]
B --> D["memory.go"]
B --> E["cpu.go"]
B --> F["sensor.go"]
B --> G["storage.go"]
B --> H["firmware.go"]
B --> I["system.go"]
C --> J["model.go"]
D --> J
B --> K["redfish.go"]
```

图表来源
- [main.go:1-126](file://main.go#L1-L126)
- [collector.go:1-299](file://pkg/collector/collector.go#L1-L299)
- [gpu.go:1-409](file://pkg/collector/gpu.go#L1-L409)
- [memory.go:1-151](file://pkg/collector/memory.go#L1-L151)
- [model.go:1-148](file://pkg/model/model.go#L1-L148)
- [redfish.go:1-200](file://pkg/client/redfish.go#L1-L200)

章节来源
- [main.go:1-126](file://main.go#L1-L126)
- [collector.go:1-299](file://pkg/collector/collector.go#L1-L299)
- [model.go:1-148](file://pkg/model/model.go#L1-L148)
- [redfish.go:1-200](file://pkg/client/redfish.go#L1-L200)
- [go.mod:1-200](file://go.mod#L1-L200)

## 核心组件
- **GPU采集器（pkg/collector/gpu.go）**：专注于GPU设备信息收集，包括设备发现、型号识别、序列号获取、固件版本管理等
- **内存采集器（pkg/collector/memory.go）**：独立的内存信息采集模块，处理DIMM信息、容量统计等
- 采集器框架（pkg/collector/collector.go）：统一的采集生命周期管理、调度与错误处理
- 数据模型（pkg/model/model.go）：统一的GPU和内存指标数据结构
- Redfish客户端（pkg/client/redfish.go）：通过Redfish协议获取硬件能力与状态
- 主程序（main.go）：启动采集任务、配置参数、输出结果

章节来源
- [gpu.go:1-409](file://pkg/collector/gpu.go#L1-L409)
- [memory.go:1-151](file://pkg/collector/memory.go#L1-L151)
- [collector.go:1-299](file://pkg/collector/collector.go#L1-L299)
- [model.go:1-148](file://pkg/model/model.go#L1-L148)
- [redfish.go:1-200](file://pkg/client/redfish.go#L1-L200)
- [main.go:1-126](file://main.go#L1-L126)

## 架构总览
GPU采集器整体架构如下：
- 主程序初始化并注册各采集器
- 采集器框架按周期调度GPU和内存采集器
- GPU采集器根据厂商特性选择对应SDK或命令工具
- 原始数据经标准化后写入统一模型
- 可选通过Redfish进行补充信息采集

```mermaid
sequenceDiagram
participant Main as "主程序"
participant Collector as "采集器框架"
participant GPUCollector as "GPU采集器"
participant MemoryCollector as "内存采集器"
participant SDK as "厂商SDK/命令"
participant Model as "数据模型"
participant Redfish as "Redfish客户端"
Main->>Collector : 初始化并启动调度
Collector->>GPUCollector : 周期性调用GPU采集
Collector->>MemoryCollector : 周期性调用内存采集
GPUCollector->>SDK : 查询GPU设备信息(型号/序列号/固件)
SDK-->>GPUCollector : 返回原始数据
GPUCollector->>Model : 标准化为统一结构
MemoryCollector->>Redfish : 查询内存设备信息
Redfish-->>MemoryCollector : 返回内存数据
MemoryCollector->>Model : 标准化为统一结构
GPUCollector-->>Collector : 输出GPU指标
MemoryCollector-->>Collector : 输出内存指标
Collector-->>Main : 汇总与上报
```

图表来源
- [main.go:1-126](file://main.go#L1-L126)
- [collector.go:1-299](file://pkg/collector/collector.go#L1-L299)
- [gpu.go:1-409](file://pkg/collector/gpu.go#L1-L409)
- [memory.go:1-151](file://pkg/collector/memory.go#L1-L151)
- [model.go:1-148](file://pkg/model/model.go#L1-L148)
- [redfish.go:1-200](file://pkg/client/redfish.go#L1-L200)

## 详细组件分析

### GPU采集器（pkg/collector/gpu.go）
- **功能职责**
  - 设备发现：枚举本地GPU设备，识别厂商类型（NVIDIA、AMD等）
  - 信息收集：读取GPU型号、序列号、固件版本、制造商信息等
  - 标准化处理：将不同厂商的原始数据映射到统一模型字段
  - 多卡支持：并发或串行遍历所有GPU实例，聚合指标
  - HGX系统支持：专门处理NVIDIA HGX架构的GPU设备
  - OEM扩展支持：从厂商自定义字段中提取GPU信息
- **关键流程**
  - 初始化阶段：加载厂商适配层，校验可用性与版本
  - 采集阶段：按优先级尝试多种采集源（HGX Chassis → PCIeDevices → PCIeFunctions → OEM）
  - 输出阶段：生成统一结构体，附带时间戳与设备标识
- **性能优化**
  - 批量查询减少系统调用次数
  - 合理设置采样间隔，避免高频阻塞
  - 使用缓冲与池化降低GC压力
- **兼容性与扩展**
  - 抽象厂商接口，新增厂商只需实现适配器
  - 通过配置开关启用/禁用特定采集项

```mermaid
flowchart TD
Start(["开始"]) --> Init["初始化厂商适配层"]
Init --> Detect{"是否检测到GPU?"}
Detect --> |否| ErrNoGPU["记录无GPU错误并退出"]
Detect --> |是| Enumerate["枚举GPU设备"]
Enumerate --> ForEachGPU{"遍历每个GPU"}
ForEachGPU --> HealthCheck["检查GPU健康状态"]
HealthCheck --> ReadInfo["读取设备信息(型号/序列号/固件)"]
ReadInfo --> Normalize["标准化为统一模型"]
Normalize --> Output["输出指标"]
Output --> NextCycle{"下一个采集周期?"}
NextCycle --> |是| ForEachGPU
NextCycle --> |否| End(["结束"])
```

图表来源
- [gpu.go:1-409](file://pkg/collector/gpu.go#L1-L409)

章节来源
- [gpu.go:1-409](file://pkg/collector/gpu.go#L1-L409)

### 内存采集器（pkg/collector/memory.go）
- **功能职责**
  - DIMM信息收集：从Redfish Memory集合或AMI Web API获取内存条详细信息
  - 容量统计：计算总内存容量、内存条数量、插槽分布等
  - 厂商信息：提取内存条制造商、型号、序列号等
  - 速度信息：记录内存运行频率和类型
- **关键流程**
  - 优先从Redfish Memory集合获取数据
  - 如果不可用，回退到AMI Web API接口
  - 最后从MemorySummary获取基础汇总信息
- **数据过滤**
  - 自动排除GPU显存条目（HGX_Baseboard下的DRAM）
  - 跳过空槽位和无效条目

章节来源
- [memory.go:1-151](file://pkg/collector/memory.go#L1-L151)

### 采集器框架（pkg/collector/collector.go）
- **功能职责**
  - 生命周期管理：启动、停止、重启采集任务
  - 调度策略：定时轮询、事件触发、优先级队列
  - 资源管理：goroutine池、上下文取消、优雅关闭
- **与GPU采集器的集成**
  - 注册GPU采集器为独立任务
  - 统一错误收集与日志记录
  - 提供可配置的采样间隔与超时
  - 合并来自不同来源的GPU信息（去重处理）

章节来源
- [collector.go:1-299](file://pkg/collector/collector.go#L1-L299)

### 数据模型（pkg/model/model.go）
- **统一结构**
  - GPU设备标识：厂商、型号、序列号、固件版本
  - 内存汇总信息：总容量、内存条数量、详细DIMM列表
  - 传感器数据：温度、风扇、电源等监控指标
- **设计原则**
  - 可扩展：新增指标不影响现有消费者
  - 强类型：确保序列化与传输一致性
  - 可验证：内置字段校验与默认值

章节来源
- [model.go:1-148](file://pkg/model/model.go#L1-L148)

### Redfish客户端（pkg/client/redfish.go）
- **功能职责**
  - 连接BMC Redfish服务
  - 获取硬件能力、固件版本、电源与热管理策略
  - 辅助GPU能力描述（如支持的加速引擎、最大功耗限制）
- **使用场景**
  - 在GPU采集前进行能力探测
  - 对不支持的功能进行降级处理

章节来源
- [redfish.go:1-200](file://pkg/client/redfish.go#L1-L200)

### 主程序（main.go）
- **功能职责**
  - 解析配置（采集间隔、目标GPU、输出格式）
  - 初始化采集器框架与各采集器
  - 启动调度循环与信号处理
  - 输出结果（控制台、文件、网络）

章节来源
- [main.go:1-126](file://main.go#L1-L126)

## 依赖关系分析
- **内部依赖**
  - gpu.go依赖model.go定义的结构体
  - memory.go依赖model.go定义的结构体
  - collector.go协调多个采集器，包括gpu.go和memory.go
  - redfish.go作为可选依赖，增强硬件信息
- **外部依赖**
  - NVIDIA SDK/命令行工具（如nvidia-smi）
  - AMD ROCm/ROCmgr或amdgpu相关接口
  - 操作系统内核驱动与用户态库
- **耦合度与内聚性**
  - 采集器框架与具体采集器解耦，通过接口约束
  - 数据模型集中管理，降低重复定义
  - GPU与内存采集模块完全独立，便于单独维护和升级

```mermaid
graph LR
Main["main.go"] --> Coll["collector.go"]
Coll --> GPU["gpu.go"]
Coll --> Mem["memory.go"]
GPU --> Model["model.go"]
Mem --> Model
Coll --> RF["redfish.go"]
GPU --> ExtNVIDIA["NVIDIA SDK/CLI"]
GPU --> ExtAMD["AMD SDK/CLI"]
```

图表来源
- [main.go:1-126](file://main.go#L1-L126)
- [collector.go:1-299](file://pkg/collector/collector.go#L1-L299)
- [gpu.go:1-409](file://pkg/collector/gpu.go#L1-L409)
- [memory.go:1-151](file://pkg/collector/memory.go#L1-L151)
- [model.go:1-148](file://pkg/model/model.go#L1-L148)
- [redfish.go:1-200](file://pkg/client/redfish.go#L1-L200)

章节来源
- [collector.go:1-299](file://pkg/collector/collector.go#L1-L299)
- [gpu.go:1-409](file://pkg/collector/gpu.go#L1-L409)
- [memory.go:1-151](file://pkg/collector/memory.go#L1-L151)
- [model.go:1-148](file://pkg/model/model.go#L1-L148)
- [redfish.go:1-200](file://pkg/client/redfish.go#L1-L200)

## 性能考虑
- **采样间隔与实时性**
  - 典型间隔：1-5秒；高负载场景可适当放宽至10秒
  - 关键指标（温度、功耗）可更高频，非关键指标可降低频率
- **并发与并行**
  - 多卡采集可采用goroutine并发，但需控制并发度避免I/O竞争
  - 对同一设备的多次查询应合并或缓存
- **内存与GC**
  - 复用缓冲区，避免频繁分配
  - 及时释放大对象，避免长生命周期引用
- **错误与降级**
  - 驱动不可用时回退到上一轮缓存值
  - 超时与重试策略需防雪崩

## 故障排查指南
- **常见问题**
  - 驱动未安装或版本过低：检查驱动状态与内核模块加载
  - 权限不足：确保运行用户具备访问GPU设备与工具的权限
  - 端口或BMC不可达：检查网络连通性与认证配置
  - 指标缺失或不一致：核对厂商SDK版本与采集器适配
- **GPU特定问题**
  - GPU设备无法枚举：检查PCIe插槽和BIOS设置
  - 固件版本获取失败：确认Redfish服务支持FirmwareInventory
  - HGX系统识别异常：验证Chassis路径和设备分类
- **内存相关问题**
  - DIMM信息缺失：检查Redfish Memory集合或AMI Web API可用性
  - 容量统计不准确：确认内存条槽位状态和有效性
- **自动恢复策略**
  - 智能重试与指数退避
  - 动态切换备用采集源
  - 告警与人工介入阈值

章节来源
- [collector.go:1-299](file://pkg/collector/collector.go#L1-L299)
- [gpu.go:1-409](file://pkg/collector/gpu.go#L1-L409)
- [memory.go:1-151](file://pkg/collector/memory.go#L1-L151)
- [redfish.go:1-200](file://pkg/client/redfish.go#L1-L200)

## 结论
GPU采集器通过统一的采集框架与数据模型，实现对多厂商GPU信息的标准化采集。**经过重大重构的模块化架构**显著提升了系统的可维护性和扩展性，将GPU与内存采集功能完全分离。GPU采集器专注于设备信息收集（型号、序列号、固件版本等），而内存采集器独立处理DIMM信息。结合Redfish与厂商SDK，能够覆盖GPU设备识别、多卡支持和HGX系统等特殊需求。通过合理的并发、缓存、错误处理和模块化设计，可在保证功能完整性的同时大幅提升代码质量和可维护性。

## 附录
- **术语表**
  - GPU：图形处理器
  - 利用率：GPU计算单元占用比例
  - 显存：GPU内存，用于存储纹理、模型权重等
  - 功耗：GPU瞬时功率消耗
  - Redfish：服务器管理标准接口
  - DIMM：双列直插式内存模块
  - HGX：NVIDIA的高性能GPU架构平台
- **参考实现路径**
  - GPU设备发现与枚举：[gpu.go](file://pkg/collector/gpu.go)
  - 内存信息采集：[memory.go](file://pkg/collector/memory.go)
  - 指标标准化：[model.go](file://pkg/model/model.go)
  - 采集调度：[collector.go](file://pkg/collector/collector.go)
  - BMC能力查询：[redfish.go](file://pkg/client/redfish.go)
  - 应用入口：[main.go](file://main.go)