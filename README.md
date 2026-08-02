# uro-bmc — 服务器硬件信息批量采集工具

通过 Redfish API 从 BMC 批量采集服务器硬件信息，支持单机和批量模式，输出结构化摘要与 JSON 文件。

## 功能特性

- **9 大维度并行采集**：服务器基础信息、固件版本、CPU、内存、GPU、NVSwitch、硬盘、网卡、传感器
- **自动路径发现**：兼容不同厂商 BMC 的资源 ID（如 `System_0`、`HGX_BMC_0` 等非标准命名）
- **错误容忍**：单项采集失败不影响其他项，最终汇总所有结果
- **多来源 GPU 采集**：从 Processors、PCIeDevices、PCIeFunctions、OEM 等多路径获取 GPU 信息并去重
- **批量采集**：支持通过主机列表文件批量采集多台服务器
- **零第三方依赖**：仅使用 Go 标准库

## 快速开始

### 编译

```bash
go build -o uro-bmc .
```

### 单机采集

```bash
# 使用默认参数（连接 192.168.1.135）
./uro-bmc

# 指定 BMC 地址和认证信息
./uro-bmc -host 10.0.0.1 -user admin -pass yourpassword

# 指定输出目录
./uro-bmc -host 10.0.0.1 -output ./results
```

### 批量采集

1. 创建主机列表文件 `hosts.txt`：

```
# 每行一个 BMC IP，# 开头为注释
192.168.1.135
192.168.1.136
192.168.1.137
```

2. 运行批量采集：

```bash
./uro-bmc -hosts hosts.txt -output ./results
```

## 命令行参数

| 参数 | 默认值 | 说明 |
|------|--------|------|
| `-host` | `192.168.1.135` | BMC IP 地址或主机名 |
| `-user` | `admin` | BMC 认证用户名 |
| `-pass` | `shixun908` | BMC 认证密码 |
| `-output` | `.` | JSON 输出目录 |
| `-hosts` | _(空)_ | 批量采集主机列表文件路径 |

## 输出示例

### 控制台摘要

```
============================================================
  B300 服务器硬件信息采集报告
============================================================

📋 服务器型号:  B300
🔖 序列号:      SN12345678
🕐 采集时间:    2026-08-02 19:04:03

📦 固件版本:
   BIOS:    1.2.3
   BMC:     B3-2509-05.0
   CPLD:    1.0.0

📊 硬件统计:
   CPU:    2 颗
     [1] Intel Xeon (64 核 / 128 线程)
   内存:   16 条, 总计 512 GB
   GPU:    8 块
     [1] NVIDIA B200 (SN: xxx, FW: xxx)
   硬盘:   4 块
   网卡:   2 块

🌡️  传感器状态:
   温度 / 风扇 / 电源...
   ✨ 所有传感器状态正常
============================================================
```

### JSON 输出

文件命名格式：`<序列号>_<时间戳>.json`

```json
{
  "collection_time": "2026-08-02T19:04:03+08:00",
  "server_model": "B300",
  "serial_number": "SN12345678",
  "firmware": { "bios": "1.2.3", "bmc": "B3-2509-05.0" },
  "cpus": [{ "model": "Intel Xeon", "cores": 64, "threads": 128 }],
  "memory": { "total_capacity_gb": 512, "dimm_count": 16 },
  "gpus": [{ "name": "NVIDIA B200", "serial_number": "xxx" }],
  "drives": [{ "model": "Samsung PM9A3", "capacity_gb": 960 }],
  "sensors": { "temperatures": [...], "fans": [...], "psus": [...] }
}
```

## 项目结构

```
uro_bmc/
├── main.go                      # 入口：命令行参数、主机列表、采集协调
├── go.mod                       # Go 模块（无第三方依赖）
└── pkg/
    ├── client/
    │   └── redfish.go           # Redfish HTTP 客户端（认证、TLS、请求封装）
    ├── collector/
    │   ├── collector.go         # 采集器核心：路径发现、并行任务调度、GPU 去重
    │   ├── system.go            # 服务器型号、序列号、主板信息
    │   ├── firmware.go          # BIOS / BMC / CPLD / Retimer / NVSwitch 固件
    │   ├── cpu.go               # CPU 和 GPU（来自 Processors 集合）
    │   ├── gpu.go               # GPU（PCIe 设备）和内存
    │   ├── storage.go           # 硬盘和网卡
    │   └── sensor.go            # 温度、风扇、电源传感器
    ├── model/
    │   └── model.go             # 数据结构定义（ServerInfo 及 20+ 子类型）
    └── output/
        ├── console.go           # 控制台格式化摘要输出
        └── json.go              # JSON 文件保存
```

## 采集策略

每个采集模块遵循 **多路径尝试 + 回退** 策略：

1. **路径发现**：启动时自动查询 `/redfish/v1/Systems`、`/Chassis`、`/Managers` 集合，获取实际资源 URI
2. **标准路径优先**：优先使用 Redfish 标准端点
3. **OEM 扩展回退**：标准路径失败后尝试厂商 OEM 字段（如 Pegatroncorp）
4. **集合回退**：最后尝试从全局集合（如 `/redfish/v1/Sensors`）获取

## 环境要求

- Go 1.24+
- 目标 BMC 需支持 Redfish API 并启用 HTTPS
- 网络可达目标 BMC IP
