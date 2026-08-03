package collector

import (
	"fmt"
	"strconv"
	"strings"

	"uro-bmc/pkg/model"
)

// collectMemory 采集内存信息
// 优先从 Redfish Memory 集合获取；若集合为空（部分 AMI BMC 不通过 Redfish 暴露 DIMM），
// 回退到 AMI Web API /api/host_inventory/host_interface_memory_info（与 Web UI 系统清单页同源）
func (c *Collector) collectMemory() (model.MemorySummary, error) {
	var summary model.MemorySummary

	// 方式1：Redfish Memory 集合（主 System + 其他候选 System 路径）
	memPaths := []string{c.systemPath + "/Memory"}
	for _, p := range []string{"/redfish/v1/Systems/Self/Memory", "/redfish/v1/Systems/System_0/Memory"} {
		if p != memPaths[0] {
			memPaths = append(memPaths, p)
		}
	}
	for _, basePath := range memPaths {
		members, err := c.client.GetMembers(basePath)
		if err != nil {
			continue
		}
		for _, uri := range members {
			// 排除 GPU 显存条目（HGX_Baseboard 下的 GPU_N_DRAM_0 不是主机 DIMM）
			if containsAny(uri, "GPU", "DRAM") {
				continue
			}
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
				MemoryType:   dimm.MemoryDeviceType,
				SpeedMHz:     dimm.OperatingSpeedMhz,
				Manufacturer: strings.TrimSpace(dimm.Manufacturer),
				PartNumber:   strings.TrimSpace(dimm.PartNumber),
				SerialNumber: strings.TrimSpace(dimm.SerialNumber),
			})
		}
		if summary.DimmCount > 0 {
			return summary, nil
		}
	}

	// 方式2：AMI Web API 主机清单接口（BIOS 通过 Host Interface 上报的 DIMM 详情）
	if s := c.collectMemoryFromAMI(); s.DimmCount > 0 {
		return s, nil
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

// collectMemoryFromAMI 从 AMI Web API 获取内存条详细信息
// 接口返回字段均为字符串（如 CapacityMiB: "98304"）
func (c *Collector) collectMemoryFromAMI() model.MemorySummary {
	var summary model.MemorySummary
	if c.amiClient == nil {
		return summary
	}

	var dimms []struct {
		Id                string `json:"Id"`
		Name              string `json:"Name"`
		CapacityMiB       string `json:"CapacityMiB"`
		Manufacturer      string `json:"Manufacturer"`
		SerialNumber      string `json:"SerialNumber"`
		PartNumber        string `json:"PartNumber"`
		State             string `json:"State"`
		OperatingSpeedMhz string `json:"OperatingSpeedMhz"`
		MemoryDeviceType  string `json:"MemoryDeviceType"`
		ServiceLabel      string `json:"ServiceLabel"`
	}
	if err := c.amiClient.Get("/api/host_inventory/host_interface_memory_info", &dimms); err != nil {
		return summary
	}

	for _, d := range dimms {
		capMiB, _ := strconv.Atoi(strings.TrimSpace(d.CapacityMiB))
		if capMiB == 0 {
			continue
		}
		speed, _ := strconv.Atoi(strings.TrimSpace(d.OperatingSpeedMhz))

		// 槽位优先使用丝印标签（如 CPU1_DIMM_F2），其次内部名称
		slot := strings.TrimSpace(d.ServiceLabel)
		if slot == "" || slot == "NA" {
			slot = d.Name
		}

		capGB := float64(capMiB) / 1024.0
		summary.TotalCapacityGB += capGB
		summary.DimmCount++
		summary.Dimms = append(summary.Dimms, model.MemoryDimm{
			Slot:         slot,
			CapacityGB:   capGB,
			MemoryType:   strings.TrimSpace(d.MemoryDeviceType),
			SpeedMHz:     speed,
			Manufacturer: strings.TrimSpace(d.Manufacturer),
			PartNumber:   strings.TrimSpace(d.PartNumber),
			SerialNumber: strings.TrimSpace(d.SerialNumber),
		})
	}

	if summary.DimmCount > 0 {
		fmt.Printf("  🔍 从 AMI 主机清单采集到 %d 根内存条\n", summary.DimmCount)
	}
	return summary
}
