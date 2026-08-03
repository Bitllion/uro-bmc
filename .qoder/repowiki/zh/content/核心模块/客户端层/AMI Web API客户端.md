# AMI Web API客户端

<cite>
**本文引用的文件**   
- [main.go](file://main.go)
- [README.md](file://README.md)
- [go.mod](file://go.mod)
- [amiweb.go](file://pkg/client/amiweb.go)
- [redfish.go](file://pkg/client/redfish.go)
- [model.go](file://pkg/model/model.go)
- [collector.go](file://pkg/collector/collector.go)
- [system.go](file://pkg/collector/system.go)
- [cpu.go](file://pkg/collector/cpu.go)
- [memory.go](file://pkg/collector/memory.go)
- [gpu.go](file://pkg/collector/gpu.go)
- [storage.go](file://pkg/collector/storage.go)
- [sensor.go](file://pkg/collector/sensor.go)
- [firmware.go](file://pkg/collector/firmware.go)
</cite>

## 目录
1. [简介](#简介)
2. [项目结构](#项目结构)
3. [核心组件](#核心组件)
4. [架构总览](#架构总览)
5. [详细组件分析](#详细组件分析)
6. [依赖关系分析](#依赖关系分析)
7. [性能考量](#性能考量)
8. [故障排查指南](#故障排查指南)
9. [结论](#结论)
10. [附录](#附录)

## 简介
本项目是一个面向 BMC（基板管理控制器）的服务器硬件信息批量采集工具，通过 Redfish API 与 AMI Web API 协同工作，实现多来源、多路径、容错式的数据采集。其目标是在不同厂商 BMC 资源命名差异较大的情况下，自动发现并获取系统型号、序列号、固件版本、CPU、内存、GPU、存储、网卡与传感器等关键信息，并以控制台摘要与 JSON 文件形式输出。

AMI Web API 客户端负责通过会话与 CSRF Token 认证访问 /api/* 接口，用于补充 Redfish 未暴露的数据（如 CPLD_MB/CPLD_BP 版本、内存条详情等）。Redfish 客户端则提供带缓存与并发限制的 HTTP GET 封装，确保在高并发场景下的稳定性与性能。

## 项目结构
- 入口程序 main.go：解析命令行参数、支持单机与批量模式、协调 Redfish 与 AMI Web 客户端、调用采集器并输出结果。
- pkg/client：HTTP 客户端封装
  - redfish.go：Redfish 客户端，含请求缓存、并发限制、OEM 字段提取等能力。
  - amiweb.go：AMI Web 客户端，基于 Cookie + CSRF Token 的会话管理与自动重试。
- pkg/collector：采集逻辑
  - collector.go：任务编排、路径发现、并行调度与 GPU 去重。
  - system.go：系统与主板信息（含 FRU 回退）。
  - cpu.go：处理器集合中的 CPU/GPU 识别与汇总。
  - memory.go：内存 DIMM 明细（优先 Redfish，回退 AMI 主机清单）。
  - gpu.go：多源 GPU 采集（HGX Chassis、PCIeDevices/Functions、OEM），固件版本匹配。
  - storage.go：硬盘与网卡（优先 Mellanox/NVIDIA）。
  - sensor.go：温度、风扇、电源传感器（Chassis Thermal/Sensors 与全局集合）。
  - firmware.go：BIOS/BMC/HMC/CPLD/Retimer/NVSwitch/PCIESwitch/ERoT/Microcode 等多类固件版本。
- pkg/model：统一数据模型定义（ServerInfo 及子类型）。
- go.mod：Go 模块声明（无第三方依赖）。
- README.md：使用说明、输出示例与项目结构说明。

```mermaid
graph TB
subgraph "入口"
M["main.go"]
end
subgraph "客户端层"
R["redfish.go"]
A["amiweb.go"]
end
subgraph "采集层"
C["collector.go"]
S["system.go"]
U["cpu.go"]
E["memory.go"]
G["gpu.go"]
T["storage.go"]
N["sensor.go"]
F["firmware.go"]
end
subgraph "模型层"
MD["model.go"]
end
M --> C
C --> R
C --> A
C --> MD
S --> R
U --> R
E --> R
E --> A
G --> R
T --> R
N --> R
F --> R
F --> A
```

**图表来源** 
- [main.go:21-106](file://main.go#L21-L106)
- [collector.go:31-178](file://pkg/collector/collector.go#L31-L178)
- [redfish.go:35-54](file://pkg/client/redfish.go#L35-L54)
- [amiweb.go:30-48](file://pkg/client/amiweb.go#L30-L48)
- [model.go:5-21](file://pkg/model/model.go#L5-L21)

**章节来源**
- [main.go:21-106](file://main.go#L21-L106)
- [README.md:1-151](file://README.md#L1-L151)
- [go.mod:1-4](file://go.mod#L1-L4)

## 核心组件
- AMI Web 客户端（AMIWebClient）
  - 功能：建立 HTTPS 会话、获取 CSRF Token、带鉴权 GET 请求、会话失效自动重试、Close 注销释放会话槽位。
  - 关键点：使用 cookie jar 维持会话；对 "Invalid API Call" 错误进行识别并重试一次；超时与 TLS 配置可定制。
- Redfish 客户端（RedfishClient）
  - 功能：Basic Auth 认证、GET 请求、响应缓存、并发限制、TryGet 忽略 404、GetOemField 动态解析 OEM 字段。
  - 关键点：同一进程内同一路径的响应被缓存；网络错误不缓存；并发信号量避免压垮 BMC。
- 采集器（Collector）
  - 功能：自动发现 System/Chassis/Manager 路径；并行执行 9 大维度采集任务；失败容忍；GPU 去重；从 AMI Web 回退缺失数据。
  - 关键点：discoverPaths 多源聚合；CollectAll 并发调度；mergeGPUs 按序列号或名称+固件去重。
- 数据模型（model.ServerInfo 及子类型）
  - 功能：统一描述服务器采集结果，包含固件、CPU、内存、GPU、NVSwitch、PCIESwitch、存储、网卡、传感器等。
  - 关键点：时间戳、序列号、主板/底板区分、传感器阈值与状态等。

**章节来源**
- [amiweb.go:16-162](file://pkg/client/amiweb.go#L16-L162)
- [redfish.go:14-223](file://pkg/client/redfish.go#L14-L223)
- [collector.go:12-178](file://pkg/collector/collector.go#L12-L178)
- [model.go:5-148](file://pkg/model/model.go#L5-L148)

## 架构总览
整体采用“入口协调 + 双客户端 + 采集器 + 模型”的分层架构。入口负责参数解析与流程控制；采集器负责路径发现与任务编排；Redfish 客户端提供标准 API 访问；AMI Web 客户端作为回退源补充缺失数据；最终统一为 model 结构输出。

```mermaid
sequenceDiagram
participant CLI as "命令行入口"
participant Col as "采集器 Collector"
participant RF as "Redfish 客户端"
participant AW as "AMI Web 客户端"
participant BMC as "BMC 服务"
CLI->>RF : 创建 Redfish 客户端
CLI->>AW : 创建 AMI Web 客户端
CLI->>Col : 创建采集器并设置 AMI 客户端
Col->>RF : discoverPaths() 发现 System/Chassis/Manager
par 并行采集
Col->>RF : 基础信息/固件/CPU/内存/GPU/存储/网卡/传感器
Col->>AW : 回退采集FRU/内存详情/固件版本
end
Col-->>CLI : 返回 ServerInfo 与采集结果
CLI->>AW : Close() 释放会话
CLI-->>CLI : 输出摘要与保存 JSON
```

**图表来源** 
- [main.go:64-106](file://main.go#L64-L106)
- [collector.go:31-178](file://pkg/collector/collector.go#L31-L178)
- [amiweb.go:108-139](file://pkg/client/amiweb.go#L108-L139)
- [redfish.go:119-134](file://pkg/client/redfish.go#L119-L134)

## 详细组件分析

### AMI Web 客户端（AMIWebClient）
- 设计要点
  - 会话管理：POST /api/session 登录，返回 CSRFToken；后续请求携带 X-CSRFTOKEN 头。
  - 自动重试：检测到 "Invalid API Call" 时重置会话并重试一次。
  - 资源清理：Close 调用 DELETE /api/session 释放会话槽位。
  - 安全与连接：TLS InsecureSkipVerify 便于测试环境；超时 30s；CookieJar 维护会话。
- 关键流程
  - Get(path, result)：若未登录则 login；doGet 发起请求；检测 Invalid API Call 后重试；JSON 解析到 result。
  - isInvalidAPICall(body)：判断是否为 AMI 特定错误。

```mermaid
classDiagram
class AMIWebClient {
-string baseURL
-string username
-string password
-http.Client httpClient
-sync.Mutex mu
-string csrfToken
-bool loggedIn
+NewAMIWeb(host, username, password) *AMIWebClient
+Get(path, result) error
+Close() void
-login() error
-doGet(path) ([]byte, error)
-isInvalidAPICall(body []byte) bool
}
```

**图表来源** 
- [amiweb.go:16-162](file://pkg/client/amiweb.go#L16-L162)

**章节来源**
- [amiweb.go:30-162](file://pkg/client/amiweb.go#L30-L162)

### Redfish 客户端（RedfishClient）
- 设计要点
  - 请求缓存：doGet 先查缓存，命中直接返回；未命中则限流并发获取并写入缓存。
  - 并发限制：sem 通道限制并发数，避免高并发导致 BMC 代理路径超时。
  - 错误处理：网络错误不缓存；HTTP 4xx 返回错误；TryGet 忽略 404。
  - OEM 字段：GetOemField 支持嵌套路径解析（如 Oem/Pegatroncorp/NVSwitch/FirmwareVersion）。
- 关键流程
  - Get(path, result)：调用 doGet，校验状态码，解析 JSON。
  - GetRaw(path)：返回原始字节，供上层自定义解析。
  - GetMembers(path)：解析集合成员的 @odata.id。

```mermaid
flowchart TD
Start(["Get(path, result)"]) --> CheckCache["检查缓存"]
CheckCache --> |命中| ReturnCached["返回缓存结果"]
CheckCache --> |未命中| AcquireSem["获取信号量"]
AcquireSem --> RecheckCache["再次检查缓存"]
RecheckCache --> |命中| ReturnCached
RecheckCache --> |未命中| Fetch["fetch(path) 单次请求"]
Fetch --> Status{"状态码 >= 400 ?"}
Status --> |是| Err["返回错误"]
Status --> |否| StoreCache["写入缓存"]
StoreCache --> Parse["解析 JSON 到 result"]
Parse --> End(["返回成功"])
```

**图表来源** 
- [redfish.go:56-134](file://pkg/client/redfish.go#L56-L134)

**章节来源**
- [redfish.go:35-223](file://pkg/client/redfish.go#L35-L223)

### 采集器（Collector）
- 设计要点
  - 路径发现：discoverPaths 从 Systems/Managers/Chassis 集合与 Links 中聚合实际 URI，兼容非标准 ID。
  - 并行采集：CollectAll 将 9 项任务并发执行，记录每个任务的错误以容忍单项失败。
  - GPU 去重：mergeGPUs 按序列号或名称+固件版本去重，合并来自 Processors 与 PCIe 的多源数据。
  - 回退策略：当 Redfish 不可用时，通过 AMI Web 接口获取 FRU、内存详情与固件版本。
- 关键流程
  - CollectAll：初始化 ServerInfo，构建任务列表，goroutine 并发执行，收集结果。
  - discoverPaths：选择主 System，发现 Manager 与 Chassis，必要时从 FirmwareInventory 扩展。

```mermaid
sequenceDiagram
participant Col as "Collector"
participant RF as "RedfishClient"
participant AW as "AMIWebClient"
Col->>Col : discoverPaths()
Col->>RF : GetMembers("/redfish/v1/Systems")
Col->>RF : TryGet(各 System URI)
Col->>RF : GetMembers("/redfish/v1/Managers")
Col->>RF : GetMembers("/redfish/v1/Chassis")
Col->>RF : TryGet(System.Links.Chassis)
Col->>RF : TryGet(Manager.Links.ManagerInChassis)
Col->>RF : GetMembers("/redfish/v1/UpdateService/FirmwareInventory")
Col->>Col : 构建任务列表
par 并行任务
Col->>RF : 基础信息/固件/CPU/内存/GPU/存储/网卡/传感器
Col->>AW : FRU/内存详情/固件版本
end
Col-->>Col : 合并结果并去重
```

**图表来源** 
- [collector.go:180-275](file://pkg/collector/collector.go#L180-L275)
- [collector.go:31-178](file://pkg/collector/collector.go#L31-L178)

**章节来源**
- [collector.go:12-299](file://pkg/collector/collector.go#L12-L299)

### 系统信息与主板（system.go）
- collectSystemInfo：从 System 资源获取 Model/SerialNumber，回退到 Manufacturer；从 Chassis 获取 Board 信息，否则回退 System。
- collectBoardFromChassis：优先已发现的 Chassis 路径，其次硬编码常见路径，最后遍历集合。
- collectMainboardFromFRU：通过 AMI Web /api/fru 获取主板与系统型号，提升准确性。

**章节来源**
- [system.go:9-154](file://pkg/collector/system.go#L9-L154)

### CPU 与 GPU（cpu.go）
- collectProcessors：遍历 Processors 集合，按 ProcessorType 或 Name 判断 CPU/GPU；若无有效条目，回退到 ProcessorSummary 估算。
- GPU 识别：支持 "GPU"/"FPGA"/"Accelerator" 类型，以及名称关键字匹配。

**章节来源**
- [cpu.go:7-109](file://pkg/collector/cpu.go#L7-L109)

### 内存（memory.go）
- collectMemory：优先从 Redfish Memory 集合获取 DIMM 明细，排除 GPU 显存；若为空，回退 AMI 主机清单接口；再回退 MemorySummary 总量。
- collectMemoryFromAMI：解析字符串型字段，使用 ServiceLabel 作为槽位标识。

**章节来源**
- [memory.go:11-151](file://pkg/collector/memory.go#L11-L151)

### GPU（gpu.go）
- collectGPUFromPCIe：多源采集（HGX Chassis、PCIeDevices、PCIeFunctions、OEM），按优先级返回。
- collectGPUFromHGXChassis：针对 NVIDIA HGX 系统，每个 GPU 为独立 Chassis 资源，结合 FirmwareInventory 匹配固件版本。
- parsePCIeDevice：解析设备结构与关联函数，尝试从 PCIeFunction 获取固件版本。
- collectGPUFromOem：遍历多个资源的 Oem 字段，查找 GPUs/Accelerators 数组或对象。
- isGPUPCIeDevice：基于 DeviceClass、Manufacturer、Name、Model 关键字判断 GPU。

**章节来源**
- [gpu.go:10-409](file://pkg/collector/gpu.go#L10-L409)

### 存储与网卡（storage.go）
- collectStorage：从 Storage/SimpleStorage 集合获取 Drives/Devices，容量换算 GB；若失败，回退 Chassis/Storage。
- collectNetwork：优先 NetworkAdapters，解析 Controllers 与 NetworkDeviceFunctions，提取 Mellanox OEM 字段；其次 EthernetInterfaces；filterMellanox 优先返回 Mellanox/NVIDIA 网卡。

**章节来源**
- [storage.go:7-277](file://pkg/collector/storage.go#L7-L277)

### 传感器（sensor.go）
- collectSensors：并行遍历所有 Chassis，采集 Temperature/Fan/PSU；若 Chassis 子资源失败，回退全局 /redfish/v1/Sensors。
- collectTemperatures：兼容旧版 Thermal 与新版 Sensors 集合，映射 ReadingType 到温度/转速。
- collectPSUs：兼容 Power.PowerSupplies 与 PowerSubsystem.PowerSupplies 集合。

**章节来源**
- [sensor.go:9-283](file://pkg/collector/sensor.go#L9-L283)

### 固件（firmware.go）
- collectFirmware：综合 BIOS/BMC/HMC/CPLD/Retimer/NVSwitch/PCIESwitch/ERoT/Microcode 等多来源；AMI Web /api/info/fw-info 补充缺失字段。
- getBMCVersions：区分主机 BMC 与 HGX HMC，优先 Manager.FirmwareVersion，回退 FirmwareInventory.Id。
- getCPLDVersion/getRetimerVersion/getNVSwitchVersion/getPCIESwitchVersion/getEROTVersion：多路径尝试（OEM 字段、FirmwareInventory、Chassis Oem）。
- getAllFirmwareInventory：从 UpdateService/FirmwareInventory 或 SoftwareInventory 全面采集，同时扩展 chassisPaths。

**章节来源**
- [firmware.go:10-475](file://pkg/collector/firmware.go#L10-L475)

### 数据模型（model.go）
- ServerInfo：顶层结构，包含 collection_time、server_model、serial_number、board/mainboard、firmware、cpus、memory、gpus、nvswitch、pcieswitch、drives、nics、sensors。
- 子类型：BoardInfo、FirmwareInfo、CPUInfo、MemorySummary/MemoryDimm、GPUInfo、NVSwitchInfo、PCIESwitchInfo、DriveInfo、NICInfo、SensorData/SensorReading/FanInfo/PSUInfo。
- CollectionResult：单个采集项的结果，用于错误容忍汇总。

**章节来源**
- [model.go:5-148](file://pkg/model/model.go#L5-L148)

## 依赖关系分析
- 入口 main.go 依赖 client.RedfishClient、client.AMIWebClient、collector.Collector、output（未在提供的文件中展示）。
- collector.Collector 依赖 client.RedfishClient 与可选的 client.AMIWebClient，以及 model 数据结构。
- client 包内部无外部依赖，仅使用 Go 标准库（net/http、crypto/tls、encoding/json 等）。
- 模块 go.mod 声明无第三方依赖，保证部署简洁。

```mermaid
graph LR
Main["main.go"] --> Col["collector.Collector"]
Col --> RF["client.RedfishClient"]
Col --> AW["client.AMIWebClient"]
Col --> MD["model.*"]
RF --> Std["Go 标准库"]
AW --> Std
```

**图表来源** 
- [main.go:10-13](file://main.go#L10-L13)
- [collector.go:3-10](file://pkg/collector/collector.go#L3-L10)
- [redfish.go:3-12](file://pkg/client/redfish.go#L3-L12)
- [amiweb.go:3-14](file://pkg/client/amiweb.go#L3-L14)
- [go.mod:1-4](file://go.mod#L1-L4)

**章节来源**
- [go.mod:1-4](file://go.mod#L1-L4)

## 性能考量
- Redfish 客户端
  - 响应缓存：同一路径多次请求复用结果，减少重复网络开销。
  - 并发限制：sem 通道限制并发数，避免高并发导致 BMC 代理路径超时。
  - 网络错误不缓存：瞬时失败不会污染缓存。
- 采集器
  - 并行任务：9 大维度并发采集，缩短总耗时。
  - GPU 去重：避免重复条目影响统计与输出。
- AMI Web 客户端
  - 会话重用：CSRF Token 与 Cookie 维持会话，减少登录开销。
  - 自动重试：Invalid API Call 时自动重新登录并重试一次，提高鲁棒性。
- 建议
  - 根据 BMC 负载调整 Redfish 并发信号量大小。
  - 在大规模批量采集时，合理设置输出目录与 I/O 吞吐。

[本节为通用指导，不直接分析具体文件]

## 故障排查指南
- 连接失败
  - 现象：无法连接 BMC，Get("/redfish/v1", ...) 报错。
  - 排查：检查网络可达、HTTPS/TLS 配置、用户名密码是否正确。
  - 参考：入口连通性检查与错误包装。
- AMI Web 会话失效
  - 现象：返回 "Invalid API Call"。
  - 处理：客户端自动重新登录并重试一次；若仍失败，检查会话槽位是否耗尽。
  - 参考：isInvalidAPICall 与 Get 重试逻辑。
- 路径发现失败
  - 现象：System/Chassis/Manager 路径为空或默认路径无效。
  - 处理：确认 BMC 支持的 Redfish 版本与 OEM 扩展；查看 discoverPaths 日志。
  - 参考：discoverPaths 多源聚合与 fallback。
- 内存详情缺失
  - 现象：Redfish Memory 集合为空。
  - 处理：启用 AMI Web 回退，检查 /api/host_inventory/host_interface_memory_info 可用性。
  - 参考：collectMemory 与 collectMemoryFromAMI。
- GPU 信息不完整
  - 现象：仅部分 GPU 被识别。
  - 处理：检查 PCIeDevices/Functions 与 OEM 字段；确认 FirmwareInventory 中相关条目。
  - 参考：collectGPUFromPCIe、parsePCIeDevice、collectGPUFromOem。
- 传感器数据为空
  - 现象：Thermal/Sensors 集合无数据。
  - 处理：尝试全局 /redfish/v1/Sensors；确认 BMC 版本与字段命名。
  - 参考：collectSensors 与 collectSensorsFromCollection。

**章节来源**
- [main.go:64-106](file://main.go#L64-L106)
- [amiweb.go:108-162](file://pkg/client/amiweb.go#L108-L162)
- [collector.go:180-275](file://pkg/collector/collector.go#L180-L275)
- [memory.go:11-151](file://pkg/collector/memory.go#L11-L151)
- [gpu.go:10-409](file://pkg/collector/gpu.go#L10-L409)
- [sensor.go:9-283](file://pkg/collector/sensor.go#L9-L283)

## 结论
本方案通过 Redfish 与 AMI Web API 的双通道采集，结合自动路径发现、多源回退与并发优化，能够在复杂异构的 BMC 环境中稳定获取服务器硬件信息。AMI Web 客户端作为关键回退源，显著提升了数据采集的完整性与可靠性。整体架构清晰、职责分明，易于扩展与维护。

[本节为总结性内容，不直接分析具体文件]

## 附录
- 快速开始与参数说明请参考 README.md。
- 输出格式与示例请参考 README.md 的输出示例章节。
- 模块声明与依赖情况请参考 go.mod。

**章节来源**
- [README.md:14-151](file://README.md#L14-L151)
- [go.mod:1-4](file://go.mod#L1-L4)