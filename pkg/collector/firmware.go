package collector

import (
	"encoding/json"
	"fmt"

	"uro-bmc/pkg/model"
)

// collectFirmware 采集各类固件版本信息
func (c *Collector) collectFirmware() (model.FirmwareInfo, error) {
	var fw model.FirmwareInfo

	// BIOS 版本：从 System 资源获取
	var system struct {
		BiosVersion string `json:"BiosVersion"`
	}
	if err := c.client.Get(c.systemPath, &system); err == nil {
		fw.BIOS = system.BiosVersion
	}

	// 先全面采集 FirmwareInventory/SoftwareInventory（用于多个组件）
	allFW := c.getAllFirmwareInventory()

	// BMC / HMC 固件版本：区分主机 BMC（如 Managers/Self）与 HGX HMC（HGX_BMC_0）
	fw.BMC, fw.HMC = c.getBMCVersions(allFW)

	// CPLD 固件版本：尝试 OEM 路径 + FirmwareInventory
	fw.CPLD = c.getCPLDVersion(allFW)

	// Retimer 固件版本：尝试 OEM 路径 + FirmwareInventory
	fw.Retimer = c.getRetimerVersion(allFW)

	// NVSwitch 固件版本：FirmwareInventory + OEM
	fw.NVSwitch = c.getNVSwitchVersion(allFW)

	// PCIESwitch 固件版本：FirmwareInventory
	fw.PCIESwitch = c.getPCIESwitchVersion(allFW)

	// ERoT 固件版本：FirmwareInventory
	fw.EROT = c.getEROTVersion(allFW)

	// CPLD_MB / CPLD_BP / Microcode：Redfish 未暴露，从 AMI Web API 获取（与 Web UI 产品资讯页同源）
	c.fillFirmwareFromAMI(&fw)

	return fw, nil
}

// fillFirmwareFromAMI 从 AMI Web API /api/info/fw-info 补充固件版本
// 该接口与 Web UI 产品资讯页同源，提供 CPLD_MB/CPLD_BP/Microcode 等 Redfish 缺失的版本
func (c *Collector) fillFirmwareFromAMI(fw *model.FirmwareInfo) {
	if c.amiClient == nil {
		return
	}
	var fwInfo struct {
		BMCFwVersion     string `json:"BMC_fw_version"`
		BIOSFwVersion    string `json:"BIOS_fw_version"`
		MicroCodeVersion string `json:"Micro_Code_version"`
		CPLDVersion      string `json:"CPLD_version"`
		BPCPLDVersion    string `json:"BPCPLD_version"`
	}
	if err := c.amiClient.Get("/api/info/fw-info", &fwInfo); err != nil {
		return
	}
	valid := func(v string) bool { return v != "" && v != "N/A" && v != "NA" }
	if valid(fwInfo.MicroCodeVersion) {
		fw.Microcode = fwInfo.MicroCodeVersion
	}
	if valid(fwInfo.CPLDVersion) {
		fw.CPLDMB = fwInfo.CPLDVersion
	}
	if valid(fwInfo.BPCPLDVersion) {
		fw.CPLDBP = fwInfo.BPCPLDVersion
	}
	// BMC/BIOS 回退（Web UI 显示的版本优先级最高）
	if valid(fwInfo.BMCFwVersion) {
		fw.BMC = fwInfo.BMCFwVersion
	}
	if fw.BIOS == "" && valid(fwInfo.BIOSFwVersion) {
		fw.BIOS = fwInfo.BIOSFwVersion
	}
	fmt.Printf("  🔍 AMI fw-info: BMC=%s CPLD_MB=%s CPLD_BP=%s Microcode=%s\n",
		fwInfo.BMCFwVersion, fwInfo.CPLDVersion, fwInfo.BPCPLDVersion, fwInfo.MicroCodeVersion)
}

// getBMCVersions 获取主机 BMC 和 HGX HMC 的固件版本
// 主机 BMC：非 HGX 的 Manager（如 Managers/Self，即 Web UI 显示的 BMC 固件版本）
// HMC：HGX_BMC_0 Manager（NVIDIA HGX 底板管理控制器）
func (c *Collector) getBMCVersions(allFW []softwareItem) (bmc string, hmc string) {
	// 遍历所有 Manager，按 HGX / 非 HGX 分类
	managerPaths := c.managerPaths
	if len(managerPaths) == 0 {
		managerPaths, _ = c.client.GetMembers("/redfish/v1/Managers")
	}
	if len(managerPaths) == 0 {
		managerPaths = []string{
			"/redfish/v1/Managers/Self",
			"/redfish/v1/Managers/BMC_0",
			"/redfish/v1/Managers/1",
			"/redfish/v1/Managers/BMC",
			"/redfish/v1/Managers/HGX_BMC_0",
		}
	}

	for _, path := range managerPaths {
		var mgr struct {
			FirmwareVersion string `json:"FirmwareVersion"`
			ManagerType     string `json:"ManagerType"`
		}
		if err := c.client.TryGet(path, &mgr); err != nil || mgr.FirmwareVersion == "" {
			continue
		}
		if containsAny(path, "HGX") {
			if hmc == "" {
				hmc = mgr.FirmwareVersion
			}
		} else if mgr.ManagerType == "BMC" || mgr.ManagerType == "ManagementController" || mgr.ManagerType == "" {
			if bmc == "" {
				bmc = mgr.FirmwareVersion
			}
		}
	}

	// 回退：从 FirmwareInventory 中 Id 为 BMC 的条目获取主机 BMC 版本
	if bmc == "" {
		for _, sv := range allFW {
			if sv.Id == "BMC" && sv.Version != "" {
				bmc = sv.Version
				break
			}
		}
	}

	// 再回退：若仍无主机 BMC 版本，使用 HMC 版本（纯 HGX 管理场景）
	if bmc == "" {
		bmc = hmc
	}
	return bmc, hmc
}

// getCPLDVersion 获取 CPLD 固件版本
func (c *Collector) getCPLDVersion(allFW []softwareItem) string {
	// 方式1：从 System Oem 中获取
	cpldPaths := []string{
		"Oem/Pegatroncorp/CPLD/FirmwareVersion",
		"Oem/Pegatron/CPLD/FirmwareVersion",
		"Oem/Pegatroncorp/CpldVersion",
		"Oem/Oem/CPLD/FirmwareVersion",
	}
	for _, fieldPath := range cpldPaths {
		if v, err := c.client.GetOemField(c.systemPath, fieldPath); err == nil && v != "" {
			return v
		}
	}

	// 方式2：从 Chassis Oem 中获取
	for _, fieldPath := range cpldPaths {
		for _, chPath := range c.chassisPaths {
			if v, err := c.client.GetOemField(chPath, fieldPath); err == nil && v != "" {
				return v
			}
		}
	}

	// 方式3：从 FirmwareInventory 中查找
	for _, sv := range allFW {
		if containsAny(sv.Id, "CPLD", "cpld") || containsAny(sv.Name, "CPLD", "cpld") {
			return sv.Version
		}
	}

	return ""
}

// getRetimerVersion 获取 Retimer 固件版本
func (c *Collector) getRetimerVersion(allFW []softwareItem) string {
	retimerPaths := []string{
		"Oem/Pegatroncorp/Retimer/FirmwareVersion",
		"Oem/Pegatron/Retimer/FirmwareVersion",
		"Oem/Pegatroncorp/RetimerVersion",
	}
	for _, fieldPath := range retimerPaths {
		if v, err := c.client.GetOemField(c.systemPath, fieldPath); err == nil && v != "" {
			return v
		}
	}

	// 从 FirmwareInventory 中查找
	for _, sv := range allFW {
		if containsAny(sv.Id, "Retimer", "retimer") || containsAny(sv.Name, "Retimer", "retimer") {
			return sv.Version
		}
	}

	return ""
}

// getNVSwitchVersion 获取 NVSwitch 固件版本
func (c *Collector) getNVSwitchVersion(allFW []softwareItem) string {
	// 方式1：从 FirmwareInventory 查找（排除 ERoT 条目，避免匹配到 HGX_FW_ERoT_NVSwitch）
	for _, sv := range allFW {
		if containsAny(sv.Id, "ERoT", "EROT") {
			continue
		}
		if containsAny(sv.Id, "NVSwitch", "nvswitch") || containsAny(sv.Name, "NVSwitch", "nvswitch") {
			if sv.Version != "" {
				return sv.Version
			}
		}
	}

	// 方式2：从 OEM 字段获取
	nvswitchPaths := []string{
		"Oem/Pegatroncorp/NVSwitch/FirmwareVersion",
		"Oem/Pegatron/NVSwitch/FirmwareVersion",
		"Oem/Pegatroncorp/NVSwitchVersion",
		"Oem/Nvidia/NVSwitch/FirmwareVersion",
		"Oem/NVIDIA/NVSwitch/FirmwareVersion",
	}
	for _, fieldPath := range nvswitchPaths {
		if v, err := c.client.GetOemField(c.systemPath, fieldPath); err == nil && v != "" {
			return v
		}
	}

	// 方式3：从 Chassis Oem 获取
	for _, fieldPath := range nvswitchPaths {
		for _, chPath := range c.chassisPaths {
			if v, err := c.client.GetOemField(chPath, fieldPath); err == nil && v != "" {
				return v
			}
		}
	}

	// 方式4：检查 Chassis 子资源的 Oem.NVSwitch
	for _, chPath := range c.chassisPaths {
		raw, err := c.client.GetRaw(chPath)
		if err != nil {
			continue
		}
		var data map[string]interface{}
		if json.Unmarshal(raw, &data) != nil {
			continue
		}
		if oem, ok := data["Oem"].(map[string]interface{}); ok {
			for _, vendor := range oem {
				if vm, ok := vendor.(map[string]interface{}); ok {
					if nvData, ok := vm["NVSwitch"].(map[string]interface{}); ok {
						if fw, ok := nvData["FirmwareVersion"].(string); ok {
							return fw
						}
					}
				}
			}
		}
	}

	return ""
}

// getPCIESwitchVersion 获取 PCIESwitch 固件版本
func (c *Collector) getPCIESwitchVersion(allFW []softwareItem) string {
	// 方式1：从 FirmwareInventory 查找
	for _, sv := range allFW {
		if containsAny(sv.Id, "PCIeSwitch", "PCIESwitch") || containsAny(sv.Name, "PCIeSwitch", "PCIESwitch", "PCIe Switch") {
			if sv.Version != "" {
				return sv.Version
			}
		}
	}

	// 方式2：从 OEM 字段获取
	pcieSwPaths := []string{
		"Oem/Pegatroncorp/PCIeSwitch/FirmwareVersion",
		"Oem/Pegatron/PCIeSwitch/FirmwareVersion",
		"Oem/Pegatroncorp/PCIeSwitchVersion",
		"Oem/Nvidia/PCIeSwitch/FirmwareVersion",
		"Oem/NVIDIA/PCIeSwitch/FirmwareVersion",
	}
	for _, fieldPath := range pcieSwPaths {
		if v, err := c.client.GetOemField(c.systemPath, fieldPath); err == nil && v != "" {
			return v
		}
	}
	for _, fieldPath := range pcieSwPaths {
		for _, chPath := range c.chassisPaths {
			if v, err := c.client.GetOemField(chPath, fieldPath); err == nil && v != "" {
				return v
			}
		}
	}

	return ""
}

// getEROTVersion 获取 ERoT 固件版本
func (c *Collector) getEROTVersion(allFW []softwareItem) string {
	// 从 FirmwareInventory 查找
	for _, sv := range allFW {
		if containsAny(sv.Id, "ERoT", "EROT") || containsAny(sv.Name, "ERoT", "EROT") {
			if sv.Version != "" {
				return sv.Version
			}
		}
	}
	return ""
}

// collectNVSwitch 采集 NVSwitch 信息（兼容 CollectAll 任务接口）
func (c *Collector) collectNVSwitch() (model.NVSwitchInfo, error) {
	allFW := c.getAllFirmwareInventory()
	fwVersion := c.getNVSwitchVersion(allFW)
	if fwVersion != "" {
		return model.NVSwitchInfo{FirmwareVersion: fwVersion}, nil
	}
	return model.NVSwitchInfo{}, fmt.Errorf("未找到 NVSwitch 信息")
}

// collectPCIESwitch 采集 PCIESwitch 信息
func (c *Collector) collectPCIESwitch() (model.PCIESwitchInfo, error) {
	allFW := c.getAllFirmwareInventory()
	fwVersion := c.getPCIESwitchVersion(allFW)
	if fwVersion != "" {
		return model.PCIESwitchInfo{FirmwareVersion: fwVersion}, nil
	}
	return model.PCIESwitchInfo{}, fmt.Errorf("未找到 PCIESwitch 信息")
}

type softwareItem struct {
	Name           string
	Id             string
	Version        string
	RelatedChassis []string
}

// getAllFirmwareInventory 从 UpdateService 全面采集固件/软件清单
// 同时提取 RelatedItem 中的 Chassis URI，补充到 chassisPaths
func (c *Collector) getAllFirmwareInventory() []softwareItem {
	var items []softwareItem

	paths := []string{
		"/redfish/v1/UpdateService/FirmwareInventory",
		"/redfish/v1/UpdateService/SoftwareInventory",
	}
	chassisSet := make(map[string]bool)
	for _, cp := range c.chassisPaths {
		chassisSet[cp] = true
	}

	for _, basePath := range paths {
		members, err := c.client.GetMembers(basePath)
		if err != nil {
			continue
		}
		for _, uri := range members {
			var fw struct {
				Name        string `json:"Name"`
				Version     string `json:"Version"`
				Id          string `json:"Id"`
				RelatedItem []struct {
					OdataID string `json:"@odata.id"`
				} `json:"RelatedItem"`
			}
			if err := c.client.TryGet(uri, &fw); err == nil {
				name := fw.Name
				if name == "" || name == "Software Inventory" {
					name = fw.Id
				}
				var relatedChassis []string
				for _, ri := range fw.RelatedItem {
					if ri.OdataID != "" && containsAny(ri.OdataID, "/Chassis/") {
						relatedChassis = append(relatedChassis, ri.OdataID)
						if !chassisSet[ri.OdataID] {
							chassisSet[ri.OdataID] = true
							c.chassisPaths = append(c.chassisPaths, ri.OdataID)
						}
					}
				}
				items = append(items, softwareItem{
					Name:           name,
					Id:             fw.Id,
					Version:        fw.Version,
					RelatedChassis: relatedChassis,
				})
			}
		}
		if len(items) > 0 {
			fmt.Printf("  🔍 FirmwareInventory: 从 %s 获取到 %d 个条目\n", basePath, len(items))
			return items
		}
	}
	return items
}

// discoverChassisFromFirmwareInventory 从 FirmwareInventory 发现 Chassis 路径
func (c *Collector) discoverChassisFromFirmwareInventory() {
	members, err := c.client.GetMembers("/redfish/v1/UpdateService/FirmwareInventory")
	if err != nil {
		return
	}
	chassisSet := make(map[string]bool)
	for _, cp := range c.chassisPaths {
		chassisSet[cp] = true
	}
	for _, uri := range members {
		var fw struct {
			RelatedItem []struct {
				OdataID string `json:"@odata.id"`
			} `json:"RelatedItem"`
		}
		if err := c.client.TryGet(uri, &fw); err == nil {
			for _, ri := range fw.RelatedItem {
				if ri.OdataID != "" && containsAny(ri.OdataID, "/Chassis/") && !chassisSet[ri.OdataID] {
					chassisSet[ri.OdataID] = true
					c.chassisPaths = append(c.chassisPaths, ri.OdataID)
				}
			}
		}
	}
}

func containsAny(s string, substrs ...string) bool {
	for _, sub := range substrs {
		if len(s) >= len(sub) {
			for i := 0; i <= len(s)-len(sub); i++ {
				if equalFold(s[i:i+len(sub)], sub) {
					return true
				}
			}
		}
	}
	return false
}

func equalFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		ca, cb := a[i], b[i]
		if ca >= 'A' && ca <= 'Z' {
			ca += 'a' - 'A'
		}
		if cb >= 'A' && cb <= 'Z' {
			cb += 'a' - 'A'
		}
		if ca != cb {
			return false
		}
	}
	return true
}

// toInt 将 interface{} 转为 int（JSON 解析后可能是 float64 或 string）
func toInt(v interface{}) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case string:
		// 尝试解析字符串数字
		val := 0
		for _, ch := range n {
			if ch >= '0' && ch <= '9' {
				val = val*10 + int(ch-'0')
			} else {
				break
			}
		}
		return val
	}
	return 0
}
