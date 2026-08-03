package model

import "time"

// ServerInfo 服务器采集信息的顶层结构
type ServerInfo struct {
	CollectionTime time.Time      `json:"collection_time"`
	ServerModel    string         `json:"server_model"`
	SerialNumber   string         `json:"serial_number"`
	Board          BoardInfo      `json:"board"`
	Mainboard      BoardInfo      `json:"mainboard,omitempty"` // 主板（区别于 HGX 底板）
	Firmware       FirmwareInfo   `json:"firmware"`
	CPUs           []CPUInfo      `json:"cpus"`
	Memory         MemorySummary  `json:"memory"`
	GPUs           []GPUInfo      `json:"gpus"`
	NVSwitch       NVSwitchInfo   `json:"nvswitch"`
	PCIESwitch     PCIESwitchInfo `json:"pcieswitch,omitempty"`
	Drives         []DriveInfo    `json:"drives"`
	NICs           []NICInfo      `json:"nics"`
	Power          PowerInfo      `json:"power,omitempty"`
	Sensors        SensorData     `json:"sensors"`
}

// BoardInfo 主板/底板信息
type BoardInfo struct {
	Model        string `json:"model"`
	SerialNumber string `json:"serial_number"`
	PartNumber   string `json:"part_number,omitempty"`
	Manufacturer string `json:"manufacturer,omitempty"`
}

// FirmwareInfo 固件版本信息
type FirmwareInfo struct {
	BIOS       string `json:"bios"`
	BMC        string `json:"bmc"`
	HMC        string `json:"hmc,omitempty"`       // HGX 系统的 HMC（HGX_BMC_0）固件版本
	Microcode  string `json:"microcode,omitempty"` // CPU Microcode 版本
	CPLD       string `json:"cpld,omitempty"`
	CPLDMB     string `json:"cpld_mb,omitempty"` // 主板 CPLD 版本
	CPLDBP     string `json:"cpld_bp,omitempty"` // 背板 CPLD 版本
	Retimer    string `json:"retimer,omitempty"`
	NVSwitch   string `json:"nvswitch,omitempty"`
	PCIESwitch string `json:"pcieswitch,omitempty"`
	EROT       string `json:"erot,omitempty"`
}

// CPUInfo CPU 信息
type CPUInfo struct {
	Model    string `json:"model"`
	Cores    int    `json:"cores,omitempty"`
	Threads  int    `json:"threads,omitempty"`
	MaxSpeed int    `json:"max_speed_mhz,omitempty"`
}

// MemorySummary 内存汇总信息
type MemorySummary struct {
	TotalCapacityGB float64      `json:"total_capacity_gb"`
	DimmCount       int          `json:"dimm_count"`
	Dimms           []MemoryDimm `json:"dimms"`
}

// MemoryDimm 单根内存条信息
type MemoryDimm struct {
	Slot         string  `json:"slot"`
	CapacityGB   float64 `json:"capacity_gb"`
	MemoryType   string  `json:"memory_type,omitempty"` // 如 DDR5
	SpeedMHz     int     `json:"speed_mhz"`
	Manufacturer string  `json:"manufacturer,omitempty"`
	PartNumber   string  `json:"part_number,omitempty"`
	SerialNumber string  `json:"serial_number,omitempty"`
}

// GPUInfo GPU 信息
type GPUInfo struct {
	Name            string `json:"name"`
	SerialNumber    string `json:"serial_number"`
	FirmwareVersion string `json:"firmware_version"`
	Manufacturer    string `json:"manufacturer,omitempty"`
}

// NVSwitchInfo NVSwitch 信息
type NVSwitchInfo struct {
	// FirmwareVersion 为代表性固件版本：各设备版本一致时即为该版本，供既有消费方使用
	FirmwareVersion string           `json:"firmware_version,omitempty"`
	Count           int              `json:"count,omitempty"`
	Devices         []NVSwitchDevice `json:"devices,omitempty"`
}

// NVSwitchDevice 单颗 NVSwitch 设备信息
type NVSwitchDevice struct {
	Name            string `json:"name"`
	Model           string `json:"model,omitempty"`
	Manufacturer    string `json:"manufacturer,omitempty"`
	SerialNumber    string `json:"serial_number,omitempty"`
	PartNumber      string `json:"part_number,omitempty"`
	FirmwareVersion string `json:"firmware_version,omitempty"`
	Health          string `json:"health,omitempty"`
}

// PCIESwitchInfo PCIeSwitch 信息
type PCIESwitchInfo struct {
	// FirmwareVersion 与 Web UI PCIe Switch 页面一致（HGX 平台上即管理 NIC 的固件版本）
	FirmwareVersion string             `json:"firmware_version,omitempty"`
	Count           int                `json:"count,omitempty"`
	Devices         []PCIESwitchDevice `json:"devices,omitempty"`
}

// PCIESwitchDevice 单个 PCIe Switch 设备信息
type PCIESwitchDevice struct {
	Name            string `json:"name"`
	Model           string `json:"model,omitempty"`
	Manufacturer    string `json:"manufacturer,omitempty"`
	SerialNumber    string `json:"serial_number,omitempty"`
	PartNumber      string `json:"part_number,omitempty"`
	FirmwareVersion string `json:"firmware_version,omitempty"`
	Health          string `json:"health,omitempty"`
}

// DriveInfo 硬盘信息（仅包含真实存储盘，USB 设备不计入）
type DriveInfo struct {
	Name            string  `json:"name,omitempty"` // 控制器/设备标识，如 NVMe_Controller_5
	Model           string  `json:"model"`
	SerialNumber    string  `json:"serial_number"`
	FirmwareVersion string  `json:"firmware_version,omitempty"`
	CapacityGB      float64 `json:"capacity_gb,omitempty"`
	Protocol        string  `json:"protocol,omitempty"`
}

// NICInfo 网卡信息
type NICInfo struct {
	Name         string `json:"name,omitempty"` // PCIe 位置标识（BDF），如 00_91_00
	Model        string `json:"model"`
	SerialNumber string `json:"serial_number"`
	PartNumber   string `json:"part_number"`
	Manufacturer string `json:"manufacturer,omitempty"`
}

// PowerInfo 服务器功耗信息汇总
// 顶层字段为主功耗域（当前功耗最大的 Chassis，代表整机/整托盘功耗）的读数，
// Domains 保留各功耗域明细。平均/峰值功耗仅在 BMC 提供时才有值（部分 BMC 不支持）。
type PowerInfo struct {
	PresentWatts      float64       `json:"present_watts,omitempty"`       // 当前功耗
	AverageWatts      float64       `json:"average_watts,omitempty"`       // 平均功耗（BMC 提供时）
	MaxWatts          float64       `json:"max_watts,omitempty"`           // 峰值功耗（BMC 提供时）
	MinWatts          float64       `json:"min_watts,omitempty"`           // 最小功耗（BMC 提供时）
	IntervalMinutes   int           `json:"interval_minutes,omitempty"`    // 平均/峰值统计窗口（分钟）
	LimitWatts        float64       `json:"limit_watts,omitempty"`         // 当前功耗上限设定（Power Cap）
	AllowableMaxWatts float64       `json:"allowable_max_watts,omitempty"` // 允许配置的最大功耗上限
	AllowableMinWatts float64       `json:"allowable_min_watts,omitempty"` // 允许配置的最小功耗上限
	ControlMode       string        `json:"control_mode,omitempty"`        // 功耗控制模式
	Source            string        `json:"source,omitempty"`              // 主功耗数据来源（Chassis 名）
	Domains           []PowerDomain `json:"domains,omitempty"`             // 各功耗域明细
}

// PowerDomain 单个功耗域（对应一个 Chassis 的功耗读数）
type PowerDomain struct {
	Name              string  `json:"name"`
	PresentWatts      float64 `json:"present_watts,omitempty"`
	AverageWatts      float64 `json:"average_watts,omitempty"`
	MaxWatts          float64 `json:"max_watts,omitempty"`
	MinWatts          float64 `json:"min_watts,omitempty"`
	IntervalMinutes   int     `json:"interval_minutes,omitempty"`
	LimitWatts        float64 `json:"limit_watts,omitempty"`
	AllowableMaxWatts float64 `json:"allowable_max_watts,omitempty"`
	AllowableMinWatts float64 `json:"allowable_min_watts,omitempty"`
	ControlMode       string  `json:"control_mode,omitempty"`
}

// SensorData 传感器和监控数据
type SensorData struct {
	Temperatures []SensorReading `json:"temperatures"`
	Fans         []FanInfo       `json:"fans"`
	PSUs         []PSUInfo       `json:"psus"`
}

// SensorReading 温度传感器读数
type SensorReading struct {
	Name          string  `json:"name"`
	Reading       float64 `json:"reading"`
	Unit          string  `json:"unit"`
	Status        string  `json:"status,omitempty"`
	UpperCaution  float64 `json:"upper_caution,omitempty"`
	UpperCritical float64 `json:"upper_critical,omitempty"`
}

// FanInfo 风扇信息
type FanInfo struct {
	Name    string  `json:"name"`
	Reading float64 `json:"reading"`
	Unit    string  `json:"unit"`
	Status  string  `json:"status,omitempty"`
}

// PSUInfo 电源信息
type PSUInfo struct {
	Name         string  `json:"name"`
	Status       string  `json:"status"`
	InputVoltage float64 `json:"input_voltage,omitempty"`
	InputCurrent float64 `json:"input_current,omitempty"`
	OutputPower  float64 `json:"output_power,omitempty"`
	Manufacturer string  `json:"manufacturer,omitempty"`
	Model        string  `json:"model,omitempty"`
	SerialNumber string  `json:"serial_number,omitempty"`
}

// CollectionResult 单个采集项的结果（用于错误容忍）
type CollectionResult struct {
	Name  string
	Error error
}
