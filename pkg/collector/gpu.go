package collector

import (
	"encoding/json"

	"uro-bmc/pkg/model"
)

// collectGPUFromPCIe 从 PCIeDevices/PCIeFunctions 采集 GPU 信息
// 这是对 Processors 集合中 GPU 信息的补充
func (c *Collector) collectGPUFromPCIe() ([]model.GPUInfo, error) {
	var gpus []model.GPUInfo

	// 方式1：从 PCIeDevices 集合获取
	pciePaths := []string{
		c.systemPath + "/PCIeDevices",
	}
	for _, cp := range c.chassisPaths {
		pciePaths = append(pciePaths, cp+"/PCIeDevices")
	}

	for _, basePath := range pciePaths {
		members, err := c.client.GetMembers(basePath)
		if err != nil {
			continue
		}
		for _, uri := range members {
			gpu := c.parsePCIeDevice(uri)
			if gpu != nil {
				gpus = append(gpus, *gpu)
			}
		}
		if len(gpus) > 0 {
			return gpus, nil
		}
	}

	// 方式2：从 PCIeFunctions 获取
	funcPaths := []string{
		c.systemPath + "/PCIeFunctions",
	}
	for _, cp := range c.chassisPaths {
		funcPaths = append(funcPaths, cp+"/PCIeFunctions")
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
		if len(gpus) > 0 {
			return gpus, nil
		}
	}

	// 方式3：从 Systems Oem 中查找 GPU 列表
	gpus = c.collectGPUFromOem()

	return gpus, nil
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

	raw, err := c.client.GetRaw(c.systemPath)
	if err != nil {
		return gpus
	}

	var data map[string]interface{}
	if json.Unmarshal(raw, &data) != nil {
		return gpus
	}

	oem, ok := data["Oem"].(map[string]interface{})
	if !ok {
		return gpus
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

	return gpus
}

// isGPUPCIeDevice 判断一个 PCIe 设备是否为 GPU
func isGPUPCIeDevice(deviceClass, manufacturer, name, model string) bool {
	if deviceClass == "DisplayController" || deviceClass == "Display" || deviceClass == "3DController" {
		return true
	}
	gpuKeywords := []string{"GPU", "NVIDIA", "Tesla", "A100", "H100", "B200", "B300", "A30", "V100", "T4", "L40"}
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
