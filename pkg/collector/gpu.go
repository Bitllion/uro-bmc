package collector

import (
	"encoding/json"
	"fmt"

	"uro-bmc/pkg/model"
)

// collectGPUFromPCIe 从多个源采集 GPU 信息
func (c *Collector) collectGPUFromPCIe() ([]model.GPUInfo, error) {
	// 方式0（优先）：直接从 HGX GPU Chassis 资源采集（包含完整 SN/Model/PN）
	gpus := c.collectGPUFromHGXChassis()
	if len(gpus) > 0 {
		return gpus, nil
	}

	var pcieGpus []model.GPUInfo

	// 方式1：从 PCIeDevices 集合获取
	// 构建所有可能的 PCIeDevices 路径（包括 HGX Chassis 路径）
	pciePaths := []string{
		c.systemPath + "/PCIeDevices",
	}
	for _, cp := range c.chassisPaths {
		pciePaths = append(pciePaths, cp+"/PCIeDevices")
	}
	// 添加常见的 HGX PCIe 路径（GPU 通常在 HGX Chassis 下）
	hgxPCIePaths := []string{
		"/redfish/v1/Chassis/HGX_BMC_0/PCIeDevices",
		"/redfish/v1/Chassis/BMC_0/PCIeDevices",
		"/redfish/v1/Chassis/HGX_Baseboard_0/PCIeDevices",
	}
	for _, hp := range hgxPCIePaths {
		// 避免重复
		found := false
		for _, existing := range pciePaths {
			if existing == hp {
				found = true
				break
			}
		}
		if !found {
			pciePaths = append(pciePaths, hp)
		}
	}

	for _, basePath := range pciePaths {
		members, err := c.client.GetMembers(basePath)
		if err != nil {
			continue
		}
		for _, uri := range members {
			gpu := c.parsePCIeDevice(uri)
			if gpu != nil {
				pcieGpus = append(pcieGpus, *gpu)
			}
		}
		if len(pcieGpus) > 0 {
			return pcieGpus, nil
		}
	}

	// 方式2：从 PCIeFunctions 获取
	funcPaths := []string{
		c.systemPath + "/PCIeFunctions",
	}
	for _, cp := range c.chassisPaths {
		funcPaths = append(funcPaths, cp+"/PCIeFunctions")
	}
	// 添加 HGX PCIeFunctions 路径
	hgxFuncPaths := []string{
		"/redfish/v1/Chassis/HGX_BMC_0/PCIeFunctions",
		"/redfish/v1/Chassis/BMC_0/PCIeFunctions",
		"/redfish/v1/Chassis/HGX_Baseboard_0/PCIeFunctions",
	}
	for _, hp := range hgxFuncPaths {
		found := false
		for _, existing := range funcPaths {
			if existing == hp {
				found = true
				break
			}
		}
		if !found {
			funcPaths = append(funcPaths, hp)
		}
	}
	for _, basePath := range funcPaths {
		members, err := c.client.GetMembers(basePath)
		if err != nil {
			continue
		}
		for _, uri := range members {
			var fn struct {
				Name            string `json:"Name"`
				DeviceClass     string `json:"DeviceClass"`
				FunctionType    string `json:"FunctionType"`
				VendorId        string `json:"VendorId"`
				DeviceId        string `json:"DeviceId"`
				SerialNumber    string `json:"SerialNumber"`
				FirmwareVersion string `json:"FirmwareVersion"`
				Manufacturer    string `json:"Manufacturer"`
				Model           string `json:"Model"`
			}
			if err := c.client.TryGet(uri, &fn); err != nil {
				continue
			}
			if isGPUPCIeDevice(fn.DeviceClass, fn.Manufacturer, fn.Name, fn.Model) {
				name := fn.Model
				if name == "" {
					name = fn.Name
				}
				gpus = append(gpus, model.GPUInfo{
					Name:            name,
					SerialNumber:    fn.SerialNumber,
					FirmwareVersion: fn.FirmwareVersion,
					Manufacturer:    fn.Manufacturer,
				})
			}
		}
		if len(pcieGpus) > 0 {
			return pcieGpus, nil
		}
	}

	// 方式3：从 Systems Oem 中查找 GPU 列表
	pcieGpus = c.collectGPUFromOem()

	return pcieGpus, nil
}

// collectGPUFromHGXChassis 从 HGX GPU Chassis 资源直接采集 GPU 信息
// 适用于 NVIDIA HGX 系统，每个 GPU 是独立的 Chassis 资源（如 /Chassis/HGX_GPU_0）
func (c *Collector) collectGPUFromHGXChassis() []model.GPUInfo {
	var gpus []model.GPUInfo

	// 构建候选 GPU Chassis 路径：已发现的 + 硬编码 HGX 路径
	gpuChassisPaths := []string{}
	for _, cp := range c.chassisPaths {
		if containsAny(cp, "HGX_GPU") || containsAny(cp, "GPU_") {
			gpuChassisPaths = append(gpuChassisPaths, cp)
		}
	}
	// 添加硬编码 HGX GPU 路径（0-7）
	for i := 0; i < 8; i++ {
		path := fmt.Sprintf("/redfish/v1/Chassis/HGX_GPU_%d", i)
		found := false
		for _, existing := range gpuChassisPaths {
			if existing == path {
				found = true
				break
			}
		}
		if !found {
			gpuChassisPaths = append(gpuChassisPaths, path)
		}
	}

	// 获取所有固件信息用于匹配 GPU FW 版本
	allFW := c.getAllFirmwareInventory()

	for _, chPath := range gpuChassisPaths {
		var chassis struct {
			Id           string `json:"Id"`
			Name         string `json:"Name"`
			Model        string `json:"Model"`
			SerialNumber string `json:"SerialNumber"`
			PartNumber   string `json:"PartNumber"`
			Manufacturer string `json:"Manufacturer"`
			ChassisType  string `json:"ChassisType"`
		}
		if err := c.client.TryGet(chPath, &chassis); err != nil {
			continue
		}
		// 必须是 GPU Chassis（检查 Model 包含 GPU/NVIDIA 或 Id 包含 GPU）
		if chassis.SerialNumber == "" {
			continue
		}
		if !isGPUPCIeDevice("", chassis.Manufacturer, chassis.Name, chassis.Model) {
			if !containsAny(chassis.Id, "GPU") {
				continue
			}
		}

		// 查找对应的固件版本
		fwVersion := c.findGPUFirmwareVersion(chPath, chassis.Id, allFW)

		name := chassis.Model
		if name == "" {
			name = chassis.Name
		}

		gpus = append(gpus, model.GPUInfo{
			Name:            name,
			SerialNumber:    chassis.SerialNumber,
			FirmwareVersion: fwVersion,
			Manufacturer:    chassis.Manufacturer,
		})
	}

	if len(gpus) > 0 {
		fmt.Printf("  🔍 从 HGX Chassis 采集到 %d 块 GPU\n", len(gpus))
	}
	return gpus
}

// findGPUFirmwareVersion 从 FirmwareInventory 查找 GPU 固件版本
// 匹配策略：RelatedItem Chassis URI > Id 中的 GPU 编号 > 通用 GPU FW
func (c *Collector) findGPUFirmwareVersion(chassisPath, chassisId string, allFW []softwareItem) string {
	// 策略1：从 RelatedItem 精确匹配 Chassis URI
	for _, fw := range allFW {
		for _, rc := range fw.RelatedChassis {
			if rc == chassisPath && fw.Version != "" {
				return fw.Version
			}
		}
	}
	// 策略2：从 Id 匹配 GPU 编号（如 HGX_GPU_0 -> HGX_FW_GPU_0）
	if chassisId != "" {
		for _, fw := range allFW {
			if fw.Version != "" && containsAny(fw.Id, chassisId) {
				return fw.Version
			}
		}
	}
	// 策略3：返回第一个有版本的 HGX_FW_GPU 条目
	for _, fw := range allFW {
		if fw.Version != "" && containsAny(fw.Id, "HGX_FW_GPU", "FW_GPU") {
			return fw.Version
		}
	}
	return ""
}

// parsePCIeDevice 解析单个 PCIeDevice 资源
func (c *Collector) parsePCIeDevice(uri string) *model.GPUInfo {
	raw, err := c.client.GetRaw(uri)
	if err != nil {
		return nil
	}

	var device struct {
		Name          string `json:"Name"`
		Manufacturer  string `json:"Manufacturer"`
		Model         string `json:"Model"`
		SerialNumber  string `json:"SerialNumber"`
		DeviceType    string `json:"DeviceType"`
		PCIeInterface struct {
			MaxPCIeType string `json:"MaxPCIeType"`
		} `json:"PCIeInterface"`
		Links struct {
			PCIeFunctions []struct {
				OdataID string `json:"@odata.id"`
			} `json:"PCIeFunctions"`
		} `json:"Links"`
	}
	if err := json.Unmarshal(raw, &device); err != nil {
		return nil
	}

	if !isGPUPCIeDevice("", device.Manufacturer, device.Name, device.Model) {
		return nil
	}

	gpu := &model.GPUInfo{
		Name:         device.Model,
		SerialNumber: device.SerialNumber,
		Manufacturer: device.Manufacturer,
	}
	if gpu.Name == "" {
		gpu.Name = device.Name
	}

	// 尝试从关联的 PCIeFunction 获取固件版本
	for _, fn := range device.Links.PCIeFunctions {
		var fnData struct {
			FirmwareVersion string `json:"FirmwareVersion"`
		}
		if err := c.client.TryGet(fn.OdataID, &fnData); err == nil && fnData.FirmwareVersion != "" {
			gpu.FirmwareVersion = fnData.FirmwareVersion
			break
		}
	}

	return gpu
}

// collectGPUFromOem 从 OEM 扩展获取 GPU 信息
func (c *Collector) collectGPUFromOem() []model.GPUInfo {
	var gpus []model.GPUInfo

	// 从多个资源尝试获取 OEM GPU 数据
	oemSources := []string{c.systemPath}
	for _, chPath := range c.chassisPaths {
		oemSources = append(oemSources, chPath)
	}
	// 添加 HGX 特定路径
	hgxPaths := []string{
		"/redfish/v1/Systems/HGX_Baseboard_0",
		"/redfish/v1/Chassis/HGX_BMC_0",
		"/redfish/v1/Chassis/HGX_Baseboard_0",
	}
	for _, hp := range hgxPaths {
		found := false
		for _, existing := range oemSources {
			if existing == hp {
				found = true
				break
			}
		}
		if !found {
			oemSources = append(oemSources, hp)
		}
	}

	for _, src := range oemSources {
		raw, err := c.client.GetRaw(src)
		if err != nil {
			continue
		}

		var data map[string]interface{}
		if json.Unmarshal(raw, &data) != nil {
			continue
		}

		oem, ok := data["Oem"].(map[string]interface{})
		if !ok {
			continue
		}

		// 遍历 OEM 数据查找 GPU 列表
		for _, vendorData := range oem {
			vm, ok := vendorData.(map[string]interface{})
			if !ok {
				continue
			}
			// 查找名为 "GPUs" 或 "Accelerators" 的数组
			for _, key := range []string{"GPUs", "Gpus", "Accelerators", "GPU"} {
				gpuList, ok := vm[key]
				if !ok {
					continue
				}
				switch g := gpuList.(type) {
				case []interface{}:
					for _, item := range g {
						if gm, ok := item.(map[string]interface{}); ok {
							gpu := model.GPUInfo{
								Name:            getStr(gm, "Name", "Model"),
								SerialNumber:    getStr(gm, "SerialNumber", "SN"),
								FirmwareVersion: getStr(gm, "FirmwareVersion", "FWVersion"),
								Manufacturer:    getStr(gm, "Manufacturer"),
							}
							if gpu.Name != "" {
								gpus = append(gpus, gpu)
							}
						}
					}
				case map[string]interface{}:
					gpu := model.GPUInfo{
						Name:            getStr(g, "Name", "Model"),
						SerialNumber:    getStr(g, "SerialNumber", "SN"),
						FirmwareVersion: getStr(g, "FirmwareVersion", "FWVersion"),
						Manufacturer:    getStr(g, "Manufacturer"),
					}
					if gpu.Name != "" {
						gpus = append(gpus, gpu)
					}
				}
			}
		}
		if len(gpus) > 0 {
			return gpus
		}
	}

	return gpus
}

// isGPUPCIeDevice 判断一个 PCIe 设备是否为 GPU
func isGPUPCIeDevice(deviceClass, manufacturer, name, model string) bool {
	if deviceClass == "DisplayController" || deviceClass == "Display" || deviceClass == "3DController" {
		return true
	}
	gpuKeywords := []string{
		"GPU", "NVIDIA", "Tesla", "A100", "H100", "B200", "B300", "A30", "V100", "T4", "L40",
		"H200", "H800", "A800", "L40S", "L4", "RTX", "Quadro", "GeForce",
	}
	for _, kw := range gpuKeywords {
		if containsAny(manufacturer, kw) || containsAny(name, kw) || containsAny(model, kw) {
			return true
		}
	}
	return false
}

// getStr 从 map 中按多个候选 key 获取字符串值
func getStr(m map[string]interface{}, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			if s, ok := v.(string); ok {
				return s
			}
		}
	}
	return ""
}

// collectMemory 采集内存信息
func (c *Collector) collectMemory() (model.MemorySummary, error) {
	var summary model.MemorySummary

	members, err := c.client.GetMembers(c.systemPath + "/Memory")
	if err == nil {
		for _, uri := range members {
			var dimm struct {
				Id                string `json:"Id"`
				Name              string `json:"Name"`
				MemoryDeviceType  string `json:"MemoryDeviceType"`
				CapacityMiB       int    `json:"CapacityMiB"`
				OperatingSpeedMhz int    `json:"OperatingSpeedMhz"`
				Manufacturer      string `json:"Manufacturer"`
				PartNumber        string `json:"PartNumber"`
				SerialNumber      string `json:"SerialNumber"`
				Status            struct {
					State string `json:"State"`
				} `json:"Status"`
			}
			if err := c.client.TryGet(uri, &dimm); err != nil {
				continue
			}
			// 跳过空槽位
			if dimm.CapacityMiB == 0 {
				continue
			}

			capGB := float64(dimm.CapacityMiB) / 1024.0
			summary.TotalCapacityGB += capGB
			summary.DimmCount++
			summary.Dimms = append(summary.Dimms, model.MemoryDimm{
				Slot:         dimm.Id,
				CapacityGB:   capGB,
				SpeedMHz:     dimm.OperatingSpeedMhz,
				Manufacturer: dimm.Manufacturer,
				PartNumber:   dimm.PartNumber,
				SerialNumber: dimm.SerialNumber,
			})
		}
	}

	// 回退：如果 Memory 集合不可用，从 MemorySummary 获取汇总信息
	if summary.DimmCount == 0 {
		var sysInfo struct {
			MemorySummary struct {
				TotalSystemMemoryGiB float64 `json:"TotalSystemMemoryGiB"`
			} `json:"MemorySummary"`
		}
		if e := c.client.TryGet(c.systemPath, &sysInfo); e == nil {
			if sysInfo.MemorySummary.TotalSystemMemoryGiB > 0 {
				summary.TotalCapacityGB = sysInfo.MemorySummary.TotalSystemMemoryGiB
			}
		}
	}

	return summary, nil
}
