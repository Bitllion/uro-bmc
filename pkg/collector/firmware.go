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

// getPCIESwitchVersion 获取 PCIe Switch 固件版本
// HGX B300 NVL8 平台上 Web UI "PCIe Switch" 页面展示的是 NVLink 管理 NIC（ConnectX-7 mezz）的固件版本，
// 该 BMC 的 FirmwareInventory 中并无 PCIeSwitch 条目，而 Fabrics/PCIeSwitchTopology_0/Switches 集合未实现（404）
func (c *Collector) getPCIESwitchVersion(allFW []softwareItem) string {
	// 方式1：从 FirmwareInventory 查找显式 PCIeSwitch 条目（其他平台）
	for _, sv := range allFW {
		if containsAny(sv.Id, "PCIeSwitch", "PCIESwitch") || containsAny(sv.Name, "PCIeSwitch", "PCIESwitch", "PCIe Switch") {
			if sv.Version != "" {
				return sv.Version
			}
		}
	}

	// 方式2：NVLink 管理 NIC（即 Web UI PCIe Switch 页面展示的版本），排除 ERoT 条目
	for _, sv := range allFW {
		if containsAny(sv.Id, "ERoT", "EROT") {
			continue
		}
		if containsAny(sv.Id, "NVLinkManagementNIC") || containsAny(sv.Name, "NVLinkManagementNIC") {
			if sv.Version != "" {
				return sv.Version
			}
		}
	}

	// 方式3：从 OEM 字段获取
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

// collectNVSwitch 采集 NVSwitch 信息（按设备列出 + 代表性固件版本）
func (c *Collector) collectNVSwitch() (model.NVSwitchInfo, error) {
	allFW := c.getAllFirmwareInventory()

	info := model.NVSwitchInfo{}
	info.Devices = c.collectNVSwitchDevices(allFW)
	info.Count = len(info.Devices)

	// 代表性版本：各设备版本一致时取该版本；不一致时告警并置空，避免静默掩盖差异
	versions := make(map[string]bool)
	for _, d := range info.Devices {
		if d.FirmwareVersion != "" {
			versions[d.FirmwareVersion] = true
		}
	}
	switch len(versions) {
	case 1:
		for v := range versions {
			info.FirmwareVersion = v
		}
	case 0:
		// 设备未携带版本（或未枚举到设备），回退到聚合查找
		info.FirmwareVersion = c.getNVSwitchVersion(allFW)
	default:
		fmt.Printf("  ⚠️  NVSwitch 固件版本不一致（%d 种），详见各设备版本\n", len(versions))
	}

	if info.Count > 0 {
		fmt.Printf("  🔍 采集到 %d 颗 NVSwitch\n", info.Count)
		return info, nil
	}
	if info.FirmwareVersion != "" {
		return info, nil
	}
	return info, fmt.Errorf("未找到 NVSwitch 信息")
}

// collectNVSwitchDevices 从 Chassis 资源枚举 NVSwitch 设备
// NVIDIA HGX 系统下每颗 NVSwitch 是独立 Chassis（如 /Chassis/HGX_NVSwitch_0），
// 其 ERoT 信任根是另一个 Chassis（HGX_ERoT_NVSwitch_0），必须排除
func (c *Collector) collectNVSwitchDevices(allFW []softwareItem) []model.NVSwitchDevice {
	// 候选路径：已发现的 Chassis + 硬编码 HGX 路径（应对 Chassis 集合枚举不稳定）
	var paths []string
	seen := make(map[string]bool)
	add := func(p string) {
		if !seen[p] {
			seen[p] = true
			paths = append(paths, p)
		}
	}
	for _, cp := range c.chassisPaths {
		if containsAny(cp, "NVSwitch") && !containsAny(cp, "ERoT", "EROT") {
			add(cp)
		}
	}
	for i := 0; i < 4; i++ {
		add(fmt.Sprintf("/redfish/v1/Chassis/HGX_NVSwitch_%d", i))
	}

	var devices []model.NVSwitchDevice
	for _, chPath := range paths {
		var chassis struct {
			Id           string `json:"Id"`
			Name         string `json:"Name"`
			Model        string `json:"Model"`
			SerialNumber string `json:"SerialNumber"`
			PartNumber   string `json:"PartNumber"`
			Manufacturer string `json:"Manufacturer"`
			Status       struct {
				Health string `json:"Health"`
			} `json:"Status"`
		}
		if err := c.client.TryGet(chPath, &chassis); err != nil {
			continue
		}
		// 路径存在但无设备身份信息时跳过
		if chassis.SerialNumber == "" && chassis.Model == "" {
			continue
		}

		name := chassis.Id
		if name == "" {
			name = chassis.Name
		}
		devices = append(devices, model.NVSwitchDevice{
			Name:            name,
			Model:           chassis.Model,
			Manufacturer:    chassis.Manufacturer,
			SerialNumber:    chassis.SerialNumber,
			PartNumber:      chassis.PartNumber,
			FirmwareVersion: findNVSwitchFirmwareVersion(chPath, chassis.Id, allFW),
			Health:          chassis.Status.Health,
		})
	}
	return devices
}

// findNVSwitchFirmwareVersion 为单颗 NVSwitch 匹配固件版本
// 匹配策略：RelatedItem Chassis URI 精确匹配 > Id 后缀编号匹配；两者均排除 ERoT 条目
func findNVSwitchFirmwareVersion(chassisPath, chassisId string, allFW []softwareItem) string {
	for _, fw := range allFW {
		if fw.Version == "" || containsAny(fw.Id, "ERoT", "EROT") {
			continue
		}
		for _, rc := range fw.RelatedChassis {
			if rc == chassisPath {
				return fw.Version
			}
		}
	}
	// 回退：按设备编号匹配（如 HGX_NVSwitch_0 -> HGX_FW_NVSwitch_0）
	if chassisId != "" {
		for _, fw := range allFW {
			if fw.Version == "" || containsAny(fw.Id, "ERoT", "EROT") {
				continue
			}
			if containsAny(fw.Id, chassisId) {
				return fw.Version
			}
		}
	}
	return ""
}

// collectPCIESwitch 采集 PCIe Switch 信息（按设备列出 + 与 Web UI 一致的代表性版本）
func (c *Collector) collectPCIESwitch() (model.PCIESwitchInfo, error) {
	allFW := c.getAllFirmwareInventory()

	info := model.PCIESwitchInfo{
		FirmwareVersion: c.getPCIESwitchVersion(allFW),
	}
	info.Devices = c.collectPCIESwitchDevices(allFW)
	info.Count = len(info.Devices)

	if info.Count > 0 {
		fmt.Printf("  🔍 采集到 %d 个 PCIe Switch\n", info.Count)
	}
	if info.FirmwareVersion == "" && info.Count == 0 {
		return info, fmt.Errorf("未找到 PCIESwitch 信息")
	}
	return info, nil
}

// collectPCIESwitchDevices 枚举 PCIe Switch 设备
// 数据源二者并存：
//  1. NVLink 管理 NIC Chassis（Web UI PCIe Switch 页面对应的设备）
//  2. Redfish Fabrics 下 SwitchType 为 PCIe 的 Switch 资源（HGX 各 GPU 侧 ConnectX PCIe 交换单元）
func (c *Collector) collectPCIESwitchDevices(allFW []softwareItem) []model.PCIESwitchDevice {
	var devices []model.PCIESwitchDevice

	// 来源1：NVLink 管理 NIC（排除 ERoT chassis）
	nicCandidates := []string{}
	for _, cp := range c.chassisPaths {
		if !containsAny(cp, "NVLinkManagementNIC") || containsAny(cp, "ERoT", "EROT") {
			continue
		}
		nicCandidates = append(nicCandidates, cp)
	}
	// 集合查询不稳定时的兜底路径
	if len(nicCandidates) == 0 {
		nicCandidates = append(nicCandidates, "/redfish/v1/Chassis/HGX_NVLinkManagementNIC_0")
	}
	for _, cp := range nicCandidates {
		if d := c.readChassisAsPCIESwitch(cp, allFW); d != nil {
			devices = append(devices, *d)
		}
	}

	// 来源2：Fabrics 下的 PCIe Switch 资源
	fabrics, _ := c.client.GetMembers("/redfish/v1/Fabrics")
	for _, fabURI := range fabrics {
		var fabric struct {
			FabricType string `json:"FabricType"`
			Switches   struct {
				OdataID string `json:"@odata.id"`
			} `json:"Switches"`
		}
		if err := c.client.TryGet(fabURI, &fabric); err != nil || fabric.Switches.OdataID == "" {
			continue
		}
		if fabric.FabricType != "" && fabric.FabricType != "PCIe" {
			continue
		}
		// 部分 BMC 会声明 Switches 链接但不提供该集合（返回 404），此时自然枚举为空
		switches, _ := c.client.GetMembers(fabric.Switches.OdataID)
		for _, swURI := range switches {
			var sw struct {
				Id              string `json:"Id"`
				Name            string `json:"Name"`
				SwitchType      string `json:"SwitchType"`
				FirmwareVersion string `json:"FirmwareVersion"`
				Status          struct {
					Health string `json:"Health"`
				} `json:"Status"`
				Links struct {
					Chassis struct {
						OdataID string `json:"@odata.id"`
					} `json:"Chassis"`
				} `json:"Links"`
			}
			if err := c.client.TryGet(swURI, &sw); err != nil || sw.SwitchType != "PCIe" {
				continue
			}
			dev := model.PCIESwitchDevice{
				Name:            sw.Id,
				FirmwareVersion: sw.FirmwareVersion,
				Health:          sw.Status.Health,
			}
			if dev.Name == "" {
				dev.Name = sw.Name
			}
			// 设备身份（型号/SN/PN）在关联的 Chassis 上
			if chURI := sw.Links.Chassis.OdataID; chURI != "" {
				var chassis struct {
					Model        string `json:"Model"`
					Manufacturer string `json:"Manufacturer"`
					SerialNumber string `json:"SerialNumber"`
					PartNumber   string `json:"PartNumber"`
				}
				if c.client.TryGet(chURI, &chassis) == nil {
					dev.Model = chassis.Model
					dev.Manufacturer = chassis.Manufacturer
					dev.SerialNumber = chassis.SerialNumber
					dev.PartNumber = chassis.PartNumber
				}
			}
			devices = append(devices, dev)
		}
	}

	return devices
}

// readChassisAsPCIESwitch 将一个 Chassis 读为 PCIe Switch 设备，固件版本从 FirmwareInventory 关联项匹配
func (c *Collector) readChassisAsPCIESwitch(chPath string, allFW []softwareItem) *model.PCIESwitchDevice {
	var chassis struct {
		Id           string `json:"Id"`
		Name         string `json:"Name"`
		Model        string `json:"Model"`
		Manufacturer string `json:"Manufacturer"`
		SerialNumber string `json:"SerialNumber"`
		PartNumber   string `json:"PartNumber"`
		Status       struct {
			Health string `json:"Health"`
		} `json:"Status"`
	}
	if err := c.client.TryGet(chPath, &chassis); err != nil {
		return nil
	}
	if chassis.SerialNumber == "" && chassis.Model == "" {
		return nil
	}
	name := chassis.Id
	if name == "" {
		name = chassis.Name
	}
	return &model.PCIESwitchDevice{
		Name:            name,
		Model:           chassis.Model,
		Manufacturer:    chassis.Manufacturer,
		SerialNumber:    chassis.SerialNumber,
		PartNumber:      chassis.PartNumber,
		FirmwareVersion: findFirmwareVersionForChassis(chPath, chassis.Id, allFW),
		Health:          chassis.Status.Health,
	}
}

// findFirmwareVersionForChassis 为指定 Chassis 匹配 FirmwareInventory 版本（排除 ERoT 条目）
func findFirmwareVersionForChassis(chassisPath, chassisId string, allFW []softwareItem) string {
	for _, fw := range allFW {
		if fw.Version == "" || containsAny(fw.Id, "ERoT", "EROT") {
			continue
		}
		for _, rc := range fw.RelatedChassis {
			if rc == chassisPath {
				return fw.Version
			}
		}
	}
	if chassisId != "" {
		for _, fw := range allFW {
			if fw.Version == "" || containsAny(fw.Id, "ERoT", "EROT") {
				continue
			}
			if containsAny(fw.Id, chassisId) {
				return fw.Version
			}
		}
	}
	return ""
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
