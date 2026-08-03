package collector

import (
	"fmt"
	"sync"
	"time"

	"uro-bmc/pkg/client"
	"uro-bmc/pkg/model"
)

// Collector 负责从 BMC 采集服务器硬件信息
type Collector struct {
	client       *client.RedfishClient
	amiClient    *client.AMIWebClient // AMI Web API 客户端（Redfish 缺失数据的回退源，可为 nil）
	systemPath   string               // 发现的主 System 资源路径，如 /redfish/v1/Systems/System_0
	chassisPaths []string             // 发现的 Chassis 资源路径列表
	managerPaths []string             // 发现的 Manager 资源路径列表
}

// New 创建一个 Collector 实例
func New(c *client.RedfishClient) *Collector {
	return &Collector{client: c}
}

// SetAMIClient 设置 AMI Web API 客户端（可选，用于 Redfish 缺失数据的回退采集）
func (col *Collector) SetAMIClient(ami *client.AMIWebClient) {
	col.amiClient = ami
}

// CollectAll 并行采集所有硬件信息，返回完整结果
// 单个采集项失败不影响其他项
func (col *Collector) CollectAll() (*model.ServerInfo, []model.CollectionResult) {
	// 先发现资源路径（不同 BMC 可能使用非标准 ID）
	col.discoverPaths()

	info := &model.ServerInfo{
		CollectionTime: time.Now(),
	}
	var results []model.CollectionResult
	var mu sync.Mutex

	type task struct {
		name string
		fn   func() error
	}

	tasks := []task{
		{"服务器基础信息", func() error {
			modelName, sn, board, err := col.collectSystemInfo()
			if err != nil {
				return err
			}
			info.ServerModel = modelName
			info.SerialNumber = sn
			info.Board = board
			// 主板/系统型号：从 BMC FRU 补充（Redfish System.Model 常为空）
			mb, sysName := col.collectMainboardFromFRU()
			info.Mainboard = mb
			if sysName != "" && (info.ServerModel == "" || info.ServerModel == "NA" || info.ServerModel == "Pegatroncorp") {
				info.ServerModel = sysName
			}
			return nil
		}},
		{"固件版本", func() error {
			fw, err := col.collectFirmware()
			if err != nil {
				return err
			}
			info.Firmware = fw
			return nil
		}},
		{"CPU 信息", func() error {
			cpus, gpus, err := col.collectProcessors()
			if err != nil {
				return err
			}
			info.CPUs = cpus
			// GPU 可能来自处理器集合
			if len(gpus) > 0 {
				info.GPUs = append(info.GPUs, gpus...)
			}
			return nil
		}},
		{"内存信息", func() error {
			mem, err := col.collectMemory()
			if err != nil {
				return err
			}
			info.Memory = mem
			return nil
		}},
		{"GPU 信息 (PCIe)", func() error {
			gpus, err := col.collectGPUFromPCIe()
			if err != nil {
				return err
			}
			if len(gpus) > 0 {
				mu.Lock()
				// 合并来自 PCIe 的 GPU 信息（去重）
				info.GPUs = mergeGPUs(info.GPUs, gpus)
				mu.Unlock()
			}
			return nil
		}},
		{"NVSwitch 信息", func() error {
			nvsw, err := col.collectNVSwitch()
			if err != nil {
				return err
			}
			info.NVSwitch = nvsw
			// 同步到 FirmwareInfo
			if nvsw.FirmwareVersion != "" && info.Firmware.NVSwitch == "" {
				info.Firmware.NVSwitch = nvsw.FirmwareVersion
			}
			return nil
		}},
		{"PCIESwitch 信息", func() error {
			psw, err := col.collectPCIESwitch()
			if err != nil {
				return err
			}
			info.PCIESwitch = psw
			// 同步到 FirmwareInfo
			if psw.FirmwareVersion != "" && info.Firmware.PCIESwitch == "" {
				info.Firmware.PCIESwitch = psw.FirmwareVersion
			}
			return nil
		}},
		{"硬盘信息", func() error {
			drives, err := col.collectStorage()
			if err != nil {
				return err
			}
			info.Drives = drives
			return nil
		}},
		{"网卡信息", func() error {
			nics, err := col.collectNetwork()
			if err != nil {
				return err
			}
			info.NICs = nics
			return nil
		}},
		{"传感器数据", func() error {
			sensors, err := col.collectSensors()
			if err != nil {
				return err
			}
			info.Sensors = sensors
			return nil
		}},
		{"功耗信息", func() error {
			power, err := col.collectPower()
			if err != nil {
				return err
			}
			info.Power = power
			return nil
		}},
	}

	var wg sync.WaitGroup
	for _, t := range tasks {
		wg.Add(1)
		go func(t task) {
			defer wg.Done()
			fmt.Printf("  ⏳ 正在采集 %s...\n", t.name)
			err := t.fn()
			mu.Lock()
			results = append(results, model.CollectionResult{
				Name:  t.name,
				Error: err,
			})
			mu.Unlock()
			if err != nil {
				fmt.Printf("  ⚠️  %s 采集失败: %v\n", t.name, err)
			} else {
				fmt.Printf("  ✅ %s 采集完成\n", t.name)
			}
		}(t)
	}
	wg.Wait()
	return info, results
}

// discoverPaths 自动发现 BMC 资源的实际路径
// 不同厂商的 BMC 可能使用不同的资源 ID（如 System_0 而非 1）
func (col *Collector) discoverPaths() {
	// ---- 发现 Systems 路径 ----
	// 优先选择包含 BiosVersion / SerialNumber 的主系统资源
	// （有些 BMC 同时暴露基板资源如 HGX_Baseboard_0 和主系统资源如 System_0）
	sysMembers, err := col.client.GetMembers("/redfish/v1/Systems")
	if err == nil && len(sysMembers) > 0 {
		col.systemPath = sysMembers[0] // 默认第一个
		for _, uri := range sysMembers {
			var probe struct {
				BiosVersion  string `json:"BiosVersion"`
				SerialNumber string `json:"SerialNumber"`
				Model        string `json:"Model"`
			}
			if e := col.client.TryGet(uri, &probe); e == nil {
				if probe.BiosVersion != "" || (probe.SerialNumber != "" && probe.Model != "NA") {
					col.systemPath = uri
					break
				}
			}
		}
		fmt.Printf("  🔍 选择 System 路径: %s\n", col.systemPath)
	}
	if col.systemPath == "" {
		col.systemPath = "/redfish/v1/Systems/1"
		fmt.Println("  🔍 使用默认 System 路径: /redfish/v1/Systems/1")
	}

	// ---- 发现 Managers 路径（在 Chassis 之前，因为 Chassis 回退需要 Manager） ----
	mgrMembers, _ := col.client.GetMembers("/redfish/v1/Managers")
	if len(mgrMembers) > 0 {
		col.managerPaths = mgrMembers
		fmt.Printf("  🔍 发现 %d 个 Manager 路径\n", len(mgrMembers))
	}

	// ---- 发现 Chassis 路径 ----
	// 策略：集合查询 + System Links + Manager Links 多源补充
	chassisSet := make(map[string]bool)

	// 来源1：直接查询 Chassis 集合
	if chassisMembers, err := col.client.GetMembers("/redfish/v1/Chassis"); err == nil {
		for _, uri := range chassisMembers {
			chassisSet[uri] = true
		}
	}

	// 来源2：从主 System 的 Links.Chassis 获取
	var sysLinks struct {
		Links struct {
			Chassis []struct {
				OdataID string `json:"@odata.id"`
			} `json:"Chassis"`
		} `json:"Links"`
	}
	if col.client.TryGet(col.systemPath, &sysLinks) == nil {
		for _, ch := range sysLinks.Links.Chassis {
			if ch.OdataID != "" {
				chassisSet[ch.OdataID] = true
			}
		}
	}

	// 来源3：从 Manager 的 Links.ManagerInChassis 获取
	for _, mgrURI := range col.managerPaths {
		var mgrLinks struct {
			Links struct {
				ManagerInChassis struct {
					OdataID string `json:"@odata.id"`
				} `json:"ManagerInChassis"`
			} `json:"Links"`
		}
		if col.client.TryGet(mgrURI, &mgrLinks) == nil {
			if mgrLinks.Links.ManagerInChassis.OdataID != "" {
				chassisSet[mgrLinks.Links.ManagerInChassis.OdataID] = true
			}
		}
	}

	for uri := range chassisSet {
		col.chassisPaths = append(col.chassisPaths, uri)
	}

	// 来源4：从 FirmwareInventory RelatedItem 发现更多 Chassis（HGX GPU/NVSwitch 等）
	col.discoverChassisFromFirmwareInventory()

	if len(col.chassisPaths) > 0 {
		fmt.Printf("  🔍 发现 %d 个 Chassis 路径\n", len(col.chassisPaths))
		for _, p := range col.chassisPaths {
			fmt.Printf("     - %s\n", p)
		}
	} else {
		col.chassisPaths = []string{"/redfish/v1/Chassis/1"}
		fmt.Println("  🔍 使用默认 Chassis 路径: /redfish/v1/Chassis/1")
	}
}

// mergeGPUs 合并两个 GPU 列表，按序列号去重（同名 GPU 可能有多个）
func mergeGPUs(existing, incoming []model.GPUInfo) []model.GPUInfo {
	seen := make(map[string]bool)
	for _, g := range existing {
		key := g.SerialNumber
		if key == "" {
			key = g.Name + "_" + g.FirmwareVersion
		}
		seen[key] = true
	}
	for _, g := range incoming {
		key := g.SerialNumber
		if key == "" {
			key = g.Name + "_" + g.FirmwareVersion
		}
		if !seen[key] {
			existing = append(existing, g)
			seen[key] = true
		}
	}
	return existing
}
