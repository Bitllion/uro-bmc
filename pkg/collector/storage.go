package collector

import (
	"uro-bmc/pkg/model"
)

// collectStorage 采集硬盘信息
func (c *Collector) collectStorage() ([]model.DriveInfo, error) {
	var drives []model.DriveInfo

	// 方式1：从 Storage 集合获取
	storagePaths := []string{
		c.systemPath + "/Storage",
		c.systemPath + "/SimpleStorage",
	}
	for _, storagePath := range storagePaths {
		members, err := c.client.GetMembers(storagePath)
		if err != nil {
			continue
		}

		for _, storageURI := range members {
			var storage struct {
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
						Health string `json:"Health"`
						State  string `json:"State"`
					} `json:"Status"`
				} `json:"Devices"`
			}
			if err := c.client.TryGet(storageURI, &storage); err != nil {
				continue
			}

			// 标准 Storage 使用 Drives 引用
			for _, driveRef := range storage.Drives {
				var drive struct {
					Model         string `json:"Model"`
					SerialNumber  string `json:"SerialNumber"`
					CapacityBytes int64  `json:"CapacityBytes"`
					Protocol      string `json:"Protocol"`
				}
				if err := c.client.TryGet(driveRef.OdataID, &drive); err != nil {
					continue
				}
				capGB := float64(drive.CapacityBytes) / (1024 * 1024 * 1024)
				drives = append(drives, model.DriveInfo{
					Model:        drive.Model,
					SerialNumber: drive.SerialNumber,
					CapacityGB:   capGB,
					Protocol:     drive.Protocol,
				})
			}

			// SimpleStorage 使用 Devices 内联数据
			for _, dev := range storage.Devices {
				if dev.Status.State == "Absent" {
					continue
				}
				capGB := float64(dev.CapacityBytes) / (1024 * 1024 * 1024)
				drives = append(drives, model.DriveInfo{
					Model:        dev.Model,
					SerialNumber: dev.SerialNumber,
					CapacityGB:   capGB,
				})
			}
		}
		if len(drives) > 0 {
			return drives, nil
		}
	}

	// 如果标准路径没获取到，尝试其他路径
	if len(drives) == 0 {
		drives = c.collectDrivesFromChassis()
	}

	return drives, nil
}

// collectDrivesFromChassis 从 Chassis 资源获取硬盘信息（部分 BMC 支持）
func (c *Collector) collectDrivesFromChassis() []model.DriveInfo {
	var drives []model.DriveInfo

	chassisMembers, _ := c.client.GetMembers("/redfish/v1/Chassis")
	for _, chassisURI := range chassisMembers {
		storageURI := chassisURI + "/Storage"
		storageMembers, err := c.client.GetMembers(storageURI)
		if err != nil {
			continue
		}
		for _, stURI := range storageMembers {
			var storage struct {
				Drives []struct {
					OdataID string `json:"@odata.id"`
				} `json:"Drives"`
			}
			if err := c.client.TryGet(stURI, &storage); err != nil {
				continue
			}
			for _, driveRef := range storage.Drives {
				var drive struct {
					Model         string `json:"Model"`
					SerialNumber  string `json:"SerialNumber"`
					CapacityBytes int64  `json:"CapacityBytes"`
					Protocol      string `json:"Protocol"`
				}
				if err := c.client.TryGet(driveRef.OdataID, &drive); err != nil {
					continue
				}
				capGB := float64(drive.CapacityBytes) / (1024 * 1024 * 1024)
				drives = append(drives, model.DriveInfo{
					Model:        drive.Model,
					SerialNumber: drive.SerialNumber,
					CapacityGB:   capGB,
					Protocol:     drive.Protocol,
				})
			}
		}
	}
	return drives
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

	return nics, nil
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
