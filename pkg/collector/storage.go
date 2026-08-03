package collector

import (
	"fmt"
	"strings"

	"uro-bmc/pkg/model"
)

// collectStorage 采集硬盘信息（只保留真实存储盘，过滤所有 USB 设备）
// 型号/序列号/固件版本优先取自 Storage.StorageControllers，容量与协议取自 Drive 资源
func (c *Collector) collectStorage() ([]model.DriveInfo, error) {
	var drives []model.DriveInfo
	seen := make(map[string]bool)
	appendDrive := func(d model.DriveInfo) {
		key := d.SerialNumber
		if key == "" {
			key = d.Model + "|" + d.Name
		}
		if key == "|" || seen[key] {
			return
		}
		seen[key] = true
		drives = append(drives, d)
	}

	// 方式1：Storage 资源（标准 Drives 引用 + StorageControllers 元数据）
	for _, stURI := range c.discoverStorageUnits() {
		for _, d := range c.readStorageUnit(stURI) {
			appendDrive(d)
		}
	}

	// 方式2：SimpleStorage 内联设备（部分 BMC 仅提供该视图）
	simplePaths := []string{c.systemPath + "/SimpleStorage"}
	for _, cp := range c.chassisPaths {
		simplePaths = append(simplePaths, cp+"/SimpleStorage")
	}
	for _, basePath := range simplePaths {
		members, err := c.client.GetMembers(basePath)
		if err != nil {
			continue
		}
		for _, uri := range members {
			var simple struct {
				Devices []struct {
					Name          string `json:"Name"`
					Model         string `json:"Model"`
					SerialNumber  string `json:"SerialNumber"`
					Manufacturer  string `json:"Manufacturer"`
					CapacityBytes int64  `json:"CapacityBytes"`
					Status        struct {
						State string `json:"State"`
					} `json:"Status"`
				} `json:"Devices"`
			}
			if err := c.client.TryGet(uri, &simple); err != nil {
				continue
			}
			for _, dev := range simple.Devices {
				if dev.Status.State == "Absent" || isUSBStorage(dev.Name, dev.Model, dev.Manufacturer) {
					continue
				}
				if !hasStorageIdentity(dev.Model, dev.SerialNumber) {
					continue
				}
				appendDrive(model.DriveInfo{
					Name:         dev.Name,
					Model:        normalizeStorageField(dev.Model),
					SerialNumber: normalizeStorageField(dev.SerialNumber),
					CapacityGB:   bytesToGB(dev.CapacityBytes),
				})
			}
		}
	}

	if len(drives) > 0 {
		fmt.Printf("  🔍 采集到 %d 块硬盘（已过滤 USB 设备）\n", len(drives))
	}
	return drives, nil
}

// discoverStorageUnits 汇总可访问的 Storage 资源 URI
// 部分 AMI BMC 的 Storage 集合返回 404 或空列表，但单个 StorageUnit 资源可正常访问，
// 因此需要从 Chassis.Links.Drives 反查，并保留按命名直接探测的兜底手段
func (c *Collector) discoverStorageUnits() []string {
	var order []string
	set := make(map[string]bool)
	add := func(uri string) {
		if uri != "" && !set[uri] {
			set[uri] = true
			order = append(order, uri)
		}
	}

	// 来源1：Storage 集合（System 与 Chassis 两处）
	collections := []string{c.systemPath + "/Storage"}
	for _, cp := range c.chassisPaths {
		collections = append(collections, cp+"/Storage")
	}
	for _, path := range collections {
		members, err := c.client.GetMembers(path)
		if err != nil {
			continue
		}
		for _, m := range members {
			add(m)
		}
	}

	// 来源2：Chassis.Links.Drives 反查所属 Storage 资源
	for _, chURI := range c.storageChassisCandidates() {
		var chassis struct {
			Links struct {
				Drives []struct {
					OdataID string `json:"@odata.id"`
				} `json:"Drives"`
			} `json:"Links"`
		}
		if err := c.client.TryGet(chURI, &chassis); err != nil {
			continue
		}
		for _, d := range chassis.Links.Drives {
			add(storageURIFromDriveURI(d.OdataID))
		}
	}

	// 来源3：按 AMI 命名直接探测（集合与 Chassis 链接均不可用时）
	if len(order) == 0 {
		miss := 0
		for i := 0; i < 32 && miss < 4; i++ {
			uri := fmt.Sprintf("%s/Storage/StorageUnit_%d", c.systemPath, i)
			var probe struct {
				Id string `json:"Id"`
			}
			if err := c.client.TryGet(uri, &probe); err != nil || probe.Id == "" {
				miss++
				continue
			}
			miss = 0
			add(uri)
		}
	}

	return order
}

// storageChassisCandidates 返回可能挂载硬盘的 Chassis 路径
// Chassis 集合在部分 BMC 上返回空列表，需补充常见 ID 兜底
func (c *Collector) storageChassisCandidates() []string {
	var candidates []string
	set := make(map[string]bool)
	for _, cp := range c.chassisPaths {
		// HGX 加速器机箱不挂载系统盘，跳过以减少无效请求
		if containsAny(cp, "HGX_") {
			continue
		}
		if !set[cp] {
			set[cp] = true
			candidates = append(candidates, cp)
		}
	}
	for _, id := range []string{"Self", "1"} {
		uri := "/redfish/v1/Chassis/" + id
		if !set[uri] {
			set[uri] = true
			candidates = append(candidates, uri)
		}
	}
	return candidates
}

// readStorageUnit 解析单个 Storage 资源，返回其中的真实存储盘
func (c *Collector) readStorageUnit(uri string) []model.DriveInfo {
	var storage struct {
		StorageControllers []struct {
			Name                         string   `json:"Name"`
			Model                        string   `json:"Model"`
			SerialNumber                 string   `json:"SerialNumber"`
			FirmwareVersion              string   `json:"FirmwareVersion"`
			Manufacturer                 string   `json:"Manufacturer"`
			SupportedDeviceProtocols     []string `json:"SupportedDeviceProtocols"`
			SupportedControllerProtocols []string `json:"SupportedControllerProtocols"`
		} `json:"StorageControllers"`
		Drives []struct {
			OdataID string `json:"@odata.id"`
		} `json:"Drives"`
		Devices []struct {
			Name          string `json:"Name"`
			Model         string `json:"Model"`
			SerialNumber  string `json:"SerialNumber"`
			Manufacturer  string `json:"Manufacturer"`
			CapacityBytes int64  `json:"CapacityBytes"`
			Status        struct {
				State string `json:"State"`
			} `json:"Status"`
		} `json:"Devices"`
	}
	if err := c.client.TryGet(uri, &storage); err != nil {
		return nil
	}

	// 控制器提供型号/序列号/固件版本，USB 控制器整体排除
	type controllerInfo struct {
		name, modelName, serial, firmware string
	}
	var controllers []controllerInfo
	for _, sc := range storage.StorageControllers {
		protocols := append(append([]string{}, sc.SupportedDeviceProtocols...), sc.SupportedControllerProtocols...)
		if isUSBStorage(sc.Name, sc.Model, sc.Manufacturer) || hasUSBProtocol(protocols) {
			continue
		}
		controllers = append(controllers, controllerInfo{
			name:      sc.Name,
			modelName: normalizeStorageField(sc.Model),
			serial:    normalizeStorageField(sc.SerialNumber),
			firmware:  normalizeStorageField(sc.FirmwareVersion),
		})
	}

	var result []model.DriveInfo
	usedController := make(map[int]bool)
	for _, ref := range storage.Drives {
		d := c.readDrive(ref.OdataID)
		if d == nil {
			continue
		}
		// 同一 Storage 单元内按顺序与控制器配对（NVMe 场景通常 1:1）
		if idx := len(result); idx < len(controllers) {
			ctrl := controllers[idx]
			usedController[idx] = true
			if d.Model == "" {
				d.Model = ctrl.modelName
			}
			if d.SerialNumber == "" {
				d.SerialNumber = ctrl.serial
			}
			if d.FirmwareVersion == "" {
				d.FirmwareVersion = ctrl.firmware
			}
			if ctrl.name != "" {
				d.Name = ctrl.name
			}
		}
		if !hasStorageIdentity(d.Model, d.SerialNumber) {
			continue
		}
		result = append(result, *d)
	}

	// 控制器已上报完整身份但无对应 Drive 资源时，直接采用控制器数据
	for idx, ctrl := range controllers {
		if usedController[idx] || !hasStorageIdentity(ctrl.modelName, ctrl.serial) {
			continue
		}
		result = append(result, model.DriveInfo{
			Name:            ctrl.name,
			Model:           ctrl.modelName,
			SerialNumber:    ctrl.serial,
			FirmwareVersion: ctrl.firmware,
		})
	}

	// 少数 BMC 把设备内联在 Storage 资源的 Devices 字段中
	for _, dev := range storage.Devices {
		if dev.Status.State == "Absent" || isUSBStorage(dev.Name, dev.Model, dev.Manufacturer) {
			continue
		}
		if !hasStorageIdentity(dev.Model, dev.SerialNumber) {
			continue
		}
		result = append(result, model.DriveInfo{
			Name:         dev.Name,
			Model:        normalizeStorageField(dev.Model),
			SerialNumber: normalizeStorageField(dev.SerialNumber),
			CapacityGB:   bytesToGB(dev.CapacityBytes),
		})
	}

	return result
}

// readDrive 解析单个 Drive 资源，USB 盘返回 nil
func (c *Collector) readDrive(uri string) *model.DriveInfo {
	var drive struct {
		Id              string `json:"Id"`
		Name            string `json:"Name"`
		Model           string `json:"Model"`
		SerialNumber    string `json:"SerialNumber"`
		Manufacturer    string `json:"Manufacturer"`
		FirmwareVersion string `json:"FirmwareVersion"`
		Revision        string `json:"Revision"`
		MediaType       string `json:"MediaType"`
		Protocol        string `json:"Protocol"`
		CapacityBytes   int64  `json:"CapacityBytes"`
		Status          struct {
			State string `json:"State"`
		} `json:"Status"`
	}
	if err := c.client.TryGet(uri, &drive); err != nil {
		return nil
	}
	if drive.Status.State == "Absent" {
		return nil
	}
	if hasUSBProtocol([]string{drive.Protocol}) || isUSBStorage(drive.Id, drive.Name, drive.Model, uri) {
		return nil
	}
	return &model.DriveInfo{
		Name:            drive.Id,
		Model:           normalizeStorageField(drive.Model),
		SerialNumber:    normalizeStorageField(drive.SerialNumber),
		FirmwareVersion: normalizeStorageField(drive.FirmwareVersion),
		CapacityGB:      bytesToGB(drive.CapacityBytes),
		Protocol:        drive.Protocol,
	}
}

// storageURIFromDriveURI 由 Drive URI 反推所属 Storage 资源 URI
// 如 .../Storage/StorageUnit_3/Drives/NVMe_Device1_NSID1 -> .../Storage/StorageUnit_3
func storageURIFromDriveURI(driveURI string) string {
	idx := strings.LastIndex(driveURI, "/Drives/")
	if idx <= 0 {
		return ""
	}
	return driveURI[:idx]
}

// isUSBStorage 判断字段中是否出现 USB 标识
func isUSBStorage(fields ...string) bool {
	for _, f := range fields {
		if containsAny(f, "USB", "Usb", "usb") {
			return true
		}
	}
	return false
}

// hasUSBProtocol 判断协议列表中是否包含 USB
func hasUSBProtocol(protocols []string) bool {
	for _, p := range protocols {
		if equalFold(p, "USB") {
			return true
		}
	}
	return false
}

// hasStorageIdentity 判断型号或序列号是否为有效值（BMC 常以 N/A 占位）
func hasStorageIdentity(modelName, serial string) bool {
	return normalizeStorageField(modelName) != "" || normalizeStorageField(serial) != ""
}

// normalizeStorageField 清理 BMC 占位值，返回空字符串
func normalizeStorageField(v string) string {
	v = strings.TrimSpace(v)
	switch {
	case v == "",
		equalFold(v, "N/A"),
		equalFold(v, "NA"),
		equalFold(v, "Not Available"),
		equalFold(v, "Unknown"),
		equalFold(v, "None"):
		return ""
	}
	return v
}

// bytesToGB 字节转 GB（按 1024 进制）
func bytesToGB(b int64) float64 {
	if b <= 0 {
		return 0
	}
	return float64(b) / (1024 * 1024 * 1024)
}

// collectNetwork 采集网卡信息（重点筛选 Mellanox 网卡）
func (c *Collector) collectNetwork() ([]model.NICInfo, error) {
	var nics []model.NICInfo

	// 方式1：从 NetworkAdapters 获取
	adapterPaths := []string{}
	for _, cp := range c.chassisPaths {
		adapterPaths = append(adapterPaths, cp+"/NetworkAdapters")
	}
	adapterPaths = append(adapterPaths, c.systemPath+"/NetworkAdapters")

	for _, basePath := range adapterPaths {
		members, err := c.client.GetMembers(basePath)
		if err != nil {
			continue
		}
		for _, uri := range members {
			adapterNICs := c.parseNetworkAdapter(uri)
			nics = append(nics, adapterNICs...)
		}
		if len(nics) > 0 {
			return filterMellanox(nics), nil
		}
	}

	// 方式2：从 EthernetInterfaces 获取
	ethPaths := []string{
		c.systemPath + "/EthernetInterfaces",
	}
	for _, cp := range c.chassisPaths {
		ethPaths = append(ethPaths, cp+"/EthernetInterfaces")
	}
	for _, basePath := range ethPaths {
		members, err := c.client.GetMembers(basePath)
		if err != nil {
			continue
		}
		for _, uri := range members {
			var eth struct {
				Name         string `json:"Name"`
				Manufacturer string `json:"Manufacturer"`
				Model        string `json:"Model"`
				PartNumber   string `json:"PartNumber"`
				SerialNumber string `json:"SerialNumber"`
			}
			if err := c.client.TryGet(uri, &eth); err != nil {
				continue
			}
			if eth.Manufacturer != "" || eth.Model != "" {
				nics = append(nics, model.NICInfo{
					Model:        eth.Model,
					SerialNumber: eth.SerialNumber,
					PartNumber:   eth.PartNumber,
					Manufacturer: eth.Manufacturer,
				})
			}
		}
		if len(nics) > 0 {
			return filterMellanox(nics), nil
		}
	}

	// 方式3：从主机 PCIe 设备识别网卡（NetworkAdapters/EthernetInterfaces 均无数据时）
	// 该 AMI BMC 的 NetworkAdapters 不暴露型号/序列号，改从 System.PCIeDevices 按
	// VendorID:DeviceID 识别网卡型号；序列号/固件写在网卡 VPD 中，带外无法读取，留空。
	if pnics := c.collectNICsFromPCIeDevices(); len(pnics) > 0 {
		fmt.Printf("  🔍 从 PCIe 设备识别到 %d 块网卡（SN/固件带外不可读）\n", len(pnics))
		return pnics, nil
	}

	return nics, nil
}

// collectNICsFromPCIeDevices 从主机 PCIe 设备列表识别网卡
// AMI 平台上 /Chassis/{id}/PCIeDevices 集合本身不可枚举，但 System.PCIeDevices 数组
// 列出了全部主机可见 PCIe 设备的引用，逐个读取按 Description=Network 过滤即可。
func (c *Collector) collectNICsFromPCIeDevices() []model.NICInfo {
	var sys struct {
		PCIeDevices []struct {
			OdataID string `json:"@odata.id"`
		} `json:"PCIeDevices"`
	}
	if err := c.client.TryGet(c.systemPath, &sys); err != nil || len(sys.PCIeDevices) == 0 {
		return nil
	}

	var nics []model.NICInfo
	seen := make(map[string]bool)
	for _, ref := range sys.PCIeDevices {
		var dev struct {
			Id           string `json:"Id"`
			Manufacturer string `json:"Manufacturer"`
			Description  string `json:"Description"`
		}
		if err := c.client.TryGet(ref.OdataID, &dev); err != nil {
			continue
		}
		// 仅保留网卡设备，排除 PCIe 桥（Bridge Device）等
		if !containsAny(dev.Description, "Network", "network") {
			continue
		}

		vendor, device := parseVendorDevice(dev.Manufacturer)
		if vendor == "" {
			// 回退：从 PCIeFunctions 读取标准 VendorId/DeviceId
			vendor, device = c.pcieFunctionVendorDevice(ref.OdataID)
		}

		modelName, mfr := nicModelFromID(vendor, device)
		if modelName == "" {
			continue
		}
		if seen[dev.Id] {
			continue
		}
		seen[dev.Id] = true
		nics = append(nics, model.NICInfo{
			Name:         formatPCIAddress(dev.Id),
			Model:        modelName,
			Manufacturer: mfr,
		})
	}
	return nics
}

// pcieFunctionVendorDevice 读取 PCIeDevice 首个功能的 VendorId/DeviceId（形如 0x15B3）
func (c *Collector) pcieFunctionVendorDevice(deviceURI string) (vendor, device string) {
	members, err := c.client.GetMembers(deviceURI + "/PCIeFunctions")
	if err != nil || len(members) == 0 {
		return "", ""
	}
	var fn struct {
		VendorId string `json:"VendorId"`
		DeviceId string `json:"DeviceId"`
	}
	if err := c.client.TryGet(members[0], &fn); err != nil {
		return "", ""
	}
	return normalizeHexID(fn.VendorId), normalizeHexID(fn.DeviceId)
}

// parseVendorDevice 解析 AMI 拼接式 Manufacturer 字段（形如 15B31021 = 厂商+设备）
func parseVendorDevice(manufacturer string) (vendor, device string) {
	m := strings.TrimSpace(manufacturer)
	if len(m) != 8 || !isHexString(m) {
		return "", ""
	}
	return strings.ToUpper(m[:4]), strings.ToUpper(m[4:])
}

// nicModelFromID 按 PCI VendorID:DeviceID 映射网卡型号与制造商
func nicModelFromID(vendor, device string) (modelName, manufacturer string) {
	switch strings.ToUpper(vendor) {
	case "15B3": // Mellanox / NVIDIA
		manufacturer = "NVIDIA/Mellanox"
		switch strings.ToUpper(device) {
		case "1017":
			modelName = "ConnectX-5"
		case "1019":
			modelName = "ConnectX-5 Ex"
		case "101B":
			modelName = "ConnectX-6"
		case "101D":
			modelName = "ConnectX-6 Dx"
		case "101F":
			modelName = "ConnectX-6 Lx"
		case "1021":
			modelName = "ConnectX-7"
		case "1023":
			modelName = "ConnectX-8"
		default:
			modelName = "Mellanox NIC (15B3:" + strings.ToUpper(device) + ")"
		}
	case "8086": // Intel
		manufacturer = "Intel"
		switch strings.ToUpper(device) {
		case "1521":
			modelName = "Intel I350"
		case "1563":
			modelName = "Intel X550"
		default:
			modelName = "Intel NIC (8086:" + strings.ToUpper(device) + ")"
		}
	default:
		if vendor != "" {
			manufacturer = vendor
			modelName = vendor + ":" + device
		}
	}
	return modelName, manufacturer
}

// formatPCIAddress 将 AMI 的 PCIe 设备 Id（形如 00_91_00 = 段_总线_设备）
// 格式化为标准 PCI 地址（域:总线:设备.功能，如 0000:91:00.0）
func formatPCIAddress(id string) string {
	parts := strings.Split(id, "_")
	if len(parts) != 3 {
		return id // 非预期格式，原样返回
	}
	domain := strings.ToLower(parts[0])
	for len(domain) < 4 {
		domain = "0" + domain
	}
	return fmt.Sprintf("%s:%s:%s.0", domain, strings.ToLower(parts[1]), strings.ToLower(parts[2]))
}

// normalizeHexID 归一化十六进制 ID：去掉 0x 前缀并转大写（如 0x15b3 -> 15B3）
func normalizeHexID(v string) string {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "0x")
	v = strings.TrimPrefix(v, "0X")
	return strings.ToUpper(v)
}

// isHexString 判断字符串是否全部为十六进制字符
func isHexString(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9', r >= 'a' && r <= 'f', r >= 'A' && r <= 'F':
		default:
			return false
		}
	}
	return true
}

// parseNetworkAdapter 解析网络适配器及其功能
func (c *Collector) parseNetworkAdapter(uri string) []model.NICInfo {
	var nics []model.NICInfo

	var adapter struct {
		Name         string `json:"Name"`
		Manufacturer string `json:"Manufacturer"`
		Model        string `json:"Model"`
		PartNumber   string `json:"PartNumber"`
		SerialNumber string `json:"SerialNumber"`
		Controllers  []struct {
			FirmwareVersion string `json:"FirmwarePackageVersion"`
			Links           struct {
				NetworkDeviceFunctions []struct {
					OdataID string `json:"@odata.id"`
				} `json:"NetworkDeviceFunctions"`
				NetworkPorts []struct {
					OdataID string `json:"@odata.id"`
				} `json:"NetworkPorts"`
			} `json:"Links"`
		} `json:"Controllers"`
	}
	if err := c.client.TryGet(uri, &adapter); err != nil {
		return nics
	}

	// 直接从适配器获取
	if adapter.Manufacturer != "" || adapter.Model != "" {
		nics = append(nics, model.NICInfo{
			Model:        adapter.Model,
			SerialNumber: adapter.SerialNumber,
			PartNumber:   adapter.PartNumber,
			Manufacturer: adapter.Manufacturer,
		})
	}

	// 从 NetworkDeviceFunctions 获取
	for _, ctrl := range adapter.Controllers {
		for _, fn := range ctrl.Links.NetworkDeviceFunctions {
			var ndf struct {
				Name           string `json:"Name"`
				NetDevFuncType string `json:"NetDevFuncType"`
				Oem            struct {
					Mellanox struct {
						PartNumber   string `json:"PartNumber"`
						SerialNumber string `json:"SerialNumber"`
					} `json:"Mellanox"`
				} `json:"Oem"`
			}
			if err := c.client.TryGet(fn.OdataID, &ndf); err != nil {
				continue
			}
			if ndf.Oem.Mellanox.PartNumber != "" || ndf.Oem.Mellanox.SerialNumber != "" {
				nics = append(nics, model.NICInfo{
					Model:        adapter.Model,
					SerialNumber: ndf.Oem.Mellanox.SerialNumber,
					PartNumber:   ndf.Oem.Mellanox.PartNumber,
					Manufacturer: adapter.Manufacturer,
				})
			}
		}
	}

	return nics
}

// filterMellanox 优先返回 Mellanox 网卡，如果没有 Mellanox 则返回全部
func filterMellanox(nics []model.NICInfo) []model.NICInfo {
	var mellanox []model.NICInfo
	for _, nic := range nics {
		if containsAny(nic.Manufacturer, "Mellanox", "NVIDIA", "Nvidia") ||
			containsAny(nic.Model, "ConnectX", "Mellanox") {
			mellanox = append(mellanox, nic)
		}
	}
	if len(mellanox) > 0 {
		return mellanox
	}
	return nics
}
