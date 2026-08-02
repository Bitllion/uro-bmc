# CPU监控

<cite>
**本文引用的文件**   
- [main.go](file://main.go)
- [redfish.go](file://pkg/client/redfish.go)
- [collector.go](file://pkg/collector/collector.go)
- [cpu.go](file://pkg/collector/cpu.go)
- [model.go](file://pkg/model/model.go)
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
本文件面向URO BMC项目的CPU监控功能，系统性阐述其实现原理与使用方式。内容涵盖：
- 通过Redfish协议获取CPU状态信息（温度、使用率、频率、功耗等）
- 数据解析与处理逻辑
- 指标定义、数据格式与性能参数
- 异常检测、告警配置与故障排除
- 与其他监控组件的集成与数据同步机制

## 项目结构
本项目采用分层模块化设计：
- 入口层：主程序负责初始化与调度
- 客户端层：封装Redfish API调用
- 采集层：按设备类型组织采集器（CPU/GPU/传感器/固件/存储/系统）
- 模型层：统一的数据结构与序列化
- 输出层：对外暴露指标或写入后端

```mermaid
graph TB
A["main.go<br/>主程序入口"] --> B["pkg/collector/collector.go<br/>采集器编排"]
B --> C["pkg/collector/cpu.go<br/>CPU采集器"]
B --> D["pkg/collector/sensor.go<br/>传感器采集器"]
B --> E["pkg/collector/system.go<br/>系统采集器"]
C --> F["pkg/client/redfish.go<br/>Redfish客户端"]
D --> F
E --> F
C --> G["pkg/model/model.go<br/>数据模型"]
D --> G
E --> G
```

图表来源 
- [main.go](file://main.go)
- [collector.go](file://pkg/collector/collector.go)
- [cpu.go](file://pkg/collector/cpu.go)
- [redfish.go](file://pkg/client/redfish.go)
- [model.go](file://pkg/model/model.go)

章节来源
- [main.go](file://main.go)
- [collector.go](file://pkg/collector/collector.go)
- [cpu.go](file://pkg/collector/cpu.go)
- [redfish.go](file://pkg/client/redfish.go)
- [model.go](file://pkg/model/model.go)

## 核心组件
- Redfish客户端：提供对BMC Redfish接口的统一访问能力，包括认证、请求构造、响应解码与错误处理。
- CPU采集器：围绕CPU对象进行指标采集，包括温度、使用率、频率、功耗等；负责将原始数据转换为标准模型。
- 采集器编排：协调各采集器的生命周期、调度周期与错误恢复。
- 数据模型：定义统一的指标结构体，便于序列化和下游消费。

章节来源
- [redfish.go](file://pkg/client/redfish.go)
- [cpu.go](file://pkg/collector/cpu.go)
- [collector.go](file://pkg/collector/collector.go)
- [model.go](file://pkg/model/model.go)

## 架构总览
下图展示了从主程序到Redfish服务端的数据流与职责划分。

```mermaid
sequenceDiagram
participant Main as "主程序"
participant Collector as "采集器编排"
participant CPU as "CPU采集器"
participant RF as "Redfish客户端"
participant BMC as "BMC Redfish服务"
Main->>Collector : 启动并注册采集任务
loop 定时轮询
Collector->>CPU : 触发CPU指标采集
CPU->>RF : 查询处理器集合/处理器实例
RF->>BMC : HTTP GET /redfish/v1/.../Processors
BMC-->>RF : JSON响应(处理器属性)
RF-->>CPU : 解析后的处理器对象
CPU->>CPU : 计算/聚合指标(温度/使用率/频率/功耗)
CPU-->>Collector : 标准指标模型
Collector-->>Main : 上报/落盘/推送
end
```

图表来源 
- [collector.go](file://pkg/collector/collector.go)
- [cpu.go](file://pkg/collector/cpu.go)
- [redfish.go](file://pkg/client/redfish.go)

## 详细组件分析

### Redfish客户端（redfish.go）
- 职责
  - 建立与BMC的连接（地址、端口、凭据）
  - 发送HTTP请求并处理鉴权与会话
  - 解析JSON响应为结构化对象
  - 统一错误码与重试策略
- 关键流程
  - 登录/会话管理
  - 资源路径构建（如处理器集合、传感器集合）
  - 响应解码与字段映射
- 错误处理
  - 网络超时、连接失败、鉴权失败、4xx/5xx响应
  - 指数退避重试与熔断保护

章节来源
- [redfish.go](file://pkg/client/redfish.go)

### CPU采集器（cpu.go）
- 职责
  - 拉取处理器集合与实例详情
  - 提取温度、使用率、频率、功耗等指标
  - 数据清洗、单位换算、缺失值处理
  - 输出标准模型供上层消费
- 指标说明
  - 温度：摄氏度，支持多核/每核温度
  - 使用率：百分比，支持瞬时与滑动平均
  - 频率：GHz/MHz，支持标称、当前、最小/最大
  - 功耗：瓦特，支持瞬时与累计
- 数据处理
  - 空值填充、越界裁剪、时间戳对齐
  - 去抖与平滑滤波（可选）

章节来源
- [cpu.go](file://pkg/collector/cpu.go)

### 采集器编排（collector.go）
- 职责
  - 注册/发现各采集器
  - 调度执行（间隔、并发、超时）
  - 健康检查与自动重启
  - 指标汇总与上报
- 关键行为
  - 周期性任务编排
  - 错误隔离与降级
  - 日志与追踪

章节来源
- [collector.go](file://pkg/collector/collector.go)

### 数据模型（model.go）
- 职责
  - 定义统一的指标结构体（名称、标签、数值、时间戳）
  - 提供序列化/反序列化方法
  - 规范单位与枚举值
- 扩展性
  - 新增指标只需扩展模型与采集器映射

章节来源
- [model.go](file://pkg/model/model.go)

### 主程序（main.go）
- 职责
  - 加载配置（BMC地址、凭据、采集间隔）
  - 初始化Redfish客户端与各采集器
  - 启动调度循环与信号处理
  - 优雅关闭与资源释放

章节来源
- [main.go](file://main.go)

## 依赖关系分析
- 模块耦合
  - 采集器编排依赖具体采集器接口
  - CPU采集器依赖Redfish客户端与数据模型
  - 主程序依赖所有子模块进行初始化
- 外部依赖
  - BMC Redfish服务（HTTP/HTTPS）
  - 标准库（网络、JSON、时间）

```mermaid
graph LR
Main["main.go"] --> Coll["collector.go"]
Coll --> CPUc["cpu.go"]
CPUc --> RFc["redfish.go"]
CPUc --> Model["model.go"]
Coll --> Sensor["sensor.go"]
Coll --> System["system.go"]
RFc --> BMC["BMC Redfish服务"]
```

图表来源 
- [main.go](file://main.go)
- [collector.go](file://pkg/collector/collector.go)
- [cpu.go](file://pkg/collector/cpu.go)
- [redfish.go](file://pkg/client/redfish.go)
- [model.go](file://pkg/model/model.go)

章节来源
- [collector.go](file://pkg/collector/collector.go)
- [cpu.go](file://pkg/collector/cpu.go)
- [redfish.go](file://pkg/client/redfish.go)
- [model.go](file://pkg/model/model.go)
- [main.go](file://main.go)

## 性能考量
- 采集频率
  - 建议默认10-30秒，高负载场景可降至5秒
- 并发控制
  - 限制并发请求数，避免压垮BMC
- 缓存与去重
  - 对不变元数据做本地缓存
  - 指标去抖与合并
- 网络优化
  - 连接复用、超时与重试策略
- 内存与CPU占用
  - 避免大对象频繁分配
  - 批量序列化与流式处理

[本节为通用指导，不直接分析具体文件]

## 故障排除指南
- 无法连接BMC
  - 检查网络连通性与防火墙
  - 确认端口与协议（HTTP/HTTPS）
  - 查看客户端日志中的连接错误
- 鉴权失败
  - 核对用户名/密码或令牌
  - 确认会话有效期与刷新策略
- 指标缺失或异常
  - 检查BMC是否启用相应功能
  - 验证字段映射与单位换算
  - 关注空值与越界处理
- 性能问题
  - 降低采集频率
  - 减少并发与请求大小
  - 启用采样与降采样

章节来源
- [redfish.go](file://pkg/client/redfish.go)
- [collector.go](file://pkg/collector/collector.go)
- [cpu.go](file://pkg/collector/cpu.go)

## 结论
本项目通过分层清晰的架构实现了基于Redfish的CPU监控能力。Redfish客户端屏蔽了底层差异，CPU采集器专注指标抽取与标准化，采集器编排保障稳定运行。建议在部署时合理设置采集频率与并发，结合告警规则与日志排查，确保监控系统的可靠性与可观测性。

[本节为总结性内容，不直接分析具体文件]

## 附录

### Redfish协议与CPU状态信息
- 常用路径
  - 处理器集合：/redfish/v1/Systems/{id}/Processors
  - 处理器实例：/redfish/v1/Systems/{id}/Processors/{id}
  - 传感器集合：/redfish/v1/Chassis/{id}/Sensors
- 关键字段
  - 处理器标识、型号、核心数、线程数
  - 温度传感器读数（摄氏度）
  - 使用率（百分比）
  - 频率（MHz/GHz）
  - 功耗（瓦特）

[本节为概念性说明，不直接分析具体文件]

### 指标定义与数据格式
- 指标项
  - cpu_temperature_celsius：温度（℃）
  - cpu_utilization_percent：使用率（%）
  - cpu_frequency_mhz：频率（MHz）
  - cpu_power_watts：功耗（W）
- 数据结构
  - 指标名、标签（主机、插槽、核心）、数值、时间戳
- 单位与范围
  - 温度：℃，典型0-100
  - 使用率：%，0-100
  - 频率：MHz/GHz，依据硬件
  - 功耗：W，依据平台

[本节为概念性说明，不直接分析具体文件]

### 配置与调用示例（步骤）
- 配置BMC连接
  - 设置地址、端口、协议、凭据
- 初始化采集器
  - 创建Redfish客户端
  - 注册CPU采集器
- 启动调度
  - 设置采集间隔
  - 启动后台任务
- 消费指标
  - 读取内存/文件/导出接口
  - 对接Prometheus或其他监控系统

章节来源
- [main.go](file://main.go)
- [collector.go](file://pkg/collector/collector.go)
- [cpu.go](file://pkg/collector/cpu.go)
- [redfish.go](file://pkg/client/redfish.go)

### 异常检测与告警配置
- 阈值告警
  - 温度过高（如>85℃）
  - 使用率持续过高（如>90%）
  - 频率异常（低于最低阈值）
  - 功耗突增（超过基线）
- 趋势告警
  - 温度上升斜率
  - 使用率持续增长
- 事件告警
  - 连接失败、鉴权失败、指标缺失

[本节为概念性说明，不直接分析具体文件]

### 与其他监控组件的集成
- 指标导出
  - Prometheus文本格式或OpenMetrics
- 日志与追踪
  - 结构化日志、链路ID
- 数据存储
  - TSDB（InfluxDB/TimescaleDB）
- 事件总线
  - Kafka/RabbitMQ

[本节为概念性说明，不直接分析具体文件]