package collector

import (
	"uro-bmc/pkg/model"
)

// collectProcessors 从 Processors 集合采集 CPU 和 GPU 信息
func (c *Collector) collectProcessors() ([]model.CPUInfo, []model.GPUInfo, error) {
	var cpus []model.CPUInfo
	var gpus []model.GPUInfo

	members, err := c.client.GetMembers(c.systemPath + "/Processors")
	if err == nil {
		for _, uri := range members {
			var proc struct {
				Id              string `json:"Id"`
				Name            string `json:"Name"`
				ProcessorType   string `json:"ProcessorType"`
				Model           string `json:"Model"`
				Manufacturer    string `json:"Manufacturer"`
				SerialNumber    string `json:"SerialNumber"`
				FirmwareVersion string `json:"FirmwareVersion"`
				TotalCores      int    `json:"TotalCores"`
				TotalThreads    int    `json:"TotalThreads"`
				MaxSpeedMHz     int    `json:"MaxSpeedMHz"`
				Status          struct {
					Health string `json:"Health"`
					State  string `json:"State"`
				} `json:"Status"`
			}
			if err := c.client.TryGet(uri, &proc); err != nil {
				continue
			}

			// 跳过无效条目（Model 为 NA/N/A/空 通常表示未安装或占位符）
			if proc.Model == "" || proc.Model == "NA" || proc.Model == "N/A" {
				continue
			}

			switch proc.ProcessorType {
			case "CPU":
				cpus = append(cpus, model.CPUInfo{
					Model:    proc.Model,
					Cores:    proc.TotalCores,
					Threads:  proc.TotalThreads,
					MaxSpeed: proc.MaxSpeedMHz,
				})
			case "GPU", "FPGA", "Accelerator":
				gpus = append(gpus, model.GPUInfo{
					Name:            proc.Model,
					SerialNumber:    proc.SerialNumber,
					FirmwareVersion: proc.FirmwareVersion,
					Manufacturer:    proc.Manufacturer,
				})
			default:
				// 部分 BMC 可能不设 ProcessorType，根据名称判断
				if containsAny(proc.Name, "GPU", "gpu", "Tesla", "NVIDIA") {
					gpus = append(gpus, model.GPUInfo{
						Name:            proc.Model,
						SerialNumber:    proc.SerialNumber,
						FirmwareVersion: proc.FirmwareVersion,
						Manufacturer:    proc.Manufacturer,
					})
				} else if proc.TotalCores > 0 {
					cpus = append(cpus, model.CPUInfo{
						Model:    proc.Model,
						Cores:    proc.TotalCores,
						Threads:  proc.TotalThreads,
						MaxSpeed: proc.MaxSpeedMHz,
					})
				}
			}
		}
	}

	// 回退：如果 Processors 集合不可用或无 CPU，从 ProcessorSummary 获取汇总信息
	if len(cpus) == 0 {
		var sysInfo struct {
			ProcessorSummary struct {
				Count     interface{} `json:"Count"`
				Model     string      `json:"Model"`
				CoreCount interface{} `json:"CoreCount"`
			} `json:"ProcessorSummary"`
		}
		if e := c.client.TryGet(c.systemPath, &sysInfo); e == nil {
			count := toInt(sysInfo.ProcessorSummary.Count)
			cores := toInt(sysInfo.ProcessorSummary.CoreCount)
			if count > 0 || cores > 0 {
				cpus = append(cpus, model.CPUInfo{
					Model:   sysInfo.ProcessorSummary.Model,
					Cores:   cores,
					Threads: cores * 2, // 估算超线程
				})
				if count > 1 {
					for i := 1; i < count; i++ {
						cpus = append(cpus, model.CPUInfo{
							Model:   sysInfo.ProcessorSummary.Model,
							Cores:   cores,
							Threads: cores * 2,
						})
					}
				}
			}
		}
	}

	return cpus, gpus, nil
}
