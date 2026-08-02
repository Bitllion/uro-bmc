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

	// BMC 固件版本：从 Manager 资源获取
	fw.BMC = c.getBMCVersion()

	// CPLD 固件版本：尝试多种路径
	fw.CPLD = c.getCPLDVersion()

	// Retimer 固件版本：尝试 OEM 路径
	fw.Retimer = c.getRetimerVersion()

	return fw, nil
}

// getBMCVersion 获取 BMC 固件版本
func (c *Collector) getBMCVersion() string {
	// 尝试常见的 Manager ID + 发现的路径
	managerPaths := []string{
		"/redfish/v1/Managers/1",
		"/redfish/v1/Managers/BMC",
		"/redfish/v1/Managers/iBMC",
	}
	managerPaths = append(managerPaths, c.managerPaths...)
	for _, path := range managerPaths {
		var mgr struct {
			FirmwareVersion string `json:"FirmwareVersion"`
		}
		if err := c.client.TryGet(path, &mgr); err == nil && mgr.FirmwareVersion != "" {
			return mgr.FirmwareVersion
		}
	}

	// 从 Managers 集合中查找
	members, err := c.client.GetMembers("/redfish/v1/Managers")
	if err != nil {
		return ""
	}
	for _, uri := range members {
		var mgr struct {
			FirmwareVersion string `json:"FirmwareVersion"`
			ManagerType     string `json:"ManagerType"`
		}
		if err := c.client.TryGet(uri, &mgr); err == nil {
			if mgr.ManagerType == "BMC" || mgr.ManagerType == "ManagementController" {
				return mgr.FirmwareVersion
			}
		}
	}
	return ""
}

// getCPLDVersion 获取 CPLD 固件版本
func (c *Collector) getCPLDVersion() string {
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
		if len(c.chassisPaths) > 0 {
			if v, err := c.client.GetOemField(c.chassisPaths[0], fieldPath); err == nil && v != "" {
				return v
			}
		}
	}

	// 方式3：从 UpdateService 的 SimpleUpdate 或 SoftwareInventory 中查找
	fwVersions := c.getSoftwareInventory()
	for _, sv := range fwVersions {
		if containsAny(sv.Name, "CPLD", "cpld") {
			return sv.Version
		}
	}

	return ""
}

// getRetimerVersion 获取 Retimer 固件版本
func (c *Collector) getRetimerVersion() string {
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

	// 从 SoftwareInventory 中查找
	fwVersions := c.getSoftwareInventory()
	for _, sv := range fwVersions {
		if containsAny(sv.Name, "Retimer", "retimer") {
			return sv.Version
		}
	}

	return ""
}

type softwareItem struct {
	Name    string
	Version string
}

// getSoftwareInventory 从 UpdateService/SoftwareInventory 获取固件列表
func (c *Collector) getSoftwareInventory() []softwareItem {
	var items []softwareItem

	paths := []string{
		"/redfish/v1/UpdateService/FirmwareInventory",
		"/redfish/v1/UpdateService/SoftwareInventory",
	}
	for _, basePath := range paths {
		members, err := c.client.GetMembers(basePath)
		if err != nil {
			continue
		}
		for _, uri := range members {
			var fw struct {
				Name    string `json:"Name"`
				Version string `json:"Version"`
				Id      string `json:"Id"`
			}
			if err := c.client.TryGet(uri, &fw); err == nil {
				name := fw.Name
				if name == "" {
					name = fw.Id
				}
				items = append(items, softwareItem{Name: name, Version: fw.Version})
			}
		}
		if len(items) > 0 {
			return items
		}
	}
	return items
}

// collectNVSwitch 采集 NVSwitch 信息
func (c *Collector) collectNVSwitch() (model.NVSwitchInfo, error) {
	var nvsw model.NVSwitchInfo

	// 方式1：从 OEM 字段获取
	nvswitchPaths := []string{
		"Oem/Pegatroncorp/NVSwitch/FirmwareVersion",
		"Oem/Pegatron/NVSwitch/FirmwareVersion",
		"Oem/Pegatroncorp/NVSwitchVersion",
	}
	for _, fieldPath := range nvswitchPaths {
		if v, err := c.client.GetOemField(c.systemPath, fieldPath); err == nil && v != "" {
			nvsw.FirmwareVersion = v
			return nvsw, nil
		}
	}

	// 方式2：从 Chassis Oem 获取
	for _, fieldPath := range nvswitchPaths {
		if len(c.chassisPaths) > 0 {
			if v, err := c.client.GetOemField(c.chassisPaths[0], fieldPath); err == nil && v != "" {
				nvsw.FirmwareVersion = v
				return nvsw, nil
			}
		}
	}

	// 方式3：从 SoftwareInventory 查找
	fwVersions := c.getSoftwareInventory()
	for _, sv := range fwVersions {
		if containsAny(sv.Name, "NVSwitch", "nvswitch", "NV-Switch") {
			nvsw.FirmwareVersion = sv.Version
			return nvsw, nil
		}
	}

	// 方式4：检查 Chassis 子资源
	chassisMembers, _ := c.client.GetMembers("/redfish/v1/Chassis")
	for _, uri := range chassisMembers {
		raw, err := c.client.GetRaw(uri)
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
							nvsw.FirmwareVersion = fw
							return nvsw, nil
						}
					}
				}
			}
		}
	}

	return nvsw, fmt.Errorf("未找到 NVSwitch 信息")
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
