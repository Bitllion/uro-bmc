package output

import (
	"fmt"
	"strings"

	"uro-bmc/pkg/model"
)

// PrintSummary 在控制台打印采集结果摘要
func PrintSummary(info *model.ServerInfo, results []model.CollectionResult) {
	fmt.Println()
	fmt.Println(strings.Repeat("=", 60))
	fmt.Println("  B300 服务器硬件信息采集报告")
	fmt.Println(strings.Repeat("=", 60))

	// 基础信息
	fmt.Printf("\n📋 服务器型号:  %s\n", info.ServerModel)
	fmt.Printf("🔖 序列号:      %s\n", info.SerialNumber)
	fmt.Printf("🕐 采集时间:    %s\n", info.CollectionTime.Format("2006-01-02 15:04:05"))

	// 主板信息
	if info.Mainboard.Model != "" {
		fmt.Printf("\n🖥️  主板:\n")
		fmt.Printf("   型号:     %s\n", info.Mainboard.Model)
		fmt.Printf("   序列号:   %s\n", valueOrNA(info.Mainboard.SerialNumber))
		if info.Mainboard.PartNumber != "" {
			fmt.Printf("   部件号:   %s\n", info.Mainboard.PartNumber)
		}
		if info.Mainboard.Manufacturer != "" {
			fmt.Printf("   制造商:   %s\n", info.Mainboard.Manufacturer)
		}
	}

	// HGX 底板信息
	if info.Board.Model != "" {
		fmt.Printf("\n🧩 底板 (HGX):\n")
		fmt.Printf("   型号:     %s\n", info.Board.Model)
		fmt.Printf("   序列号:   %s\n", valueOrNA(info.Board.SerialNumber))
		if info.Board.PartNumber != "" {
			fmt.Printf("   部件号:   %s\n", info.Board.PartNumber)
		}
		if info.Board.Manufacturer != "" {
			fmt.Printf("   制造商:   %s\n", info.Board.Manufacturer)
		}
	}

	// 固件版本
	fmt.Println("\n📦 固件版本:")
	fmt.Printf("   BIOS:        %s\n", valueOrNA(info.Firmware.BIOS))
	fmt.Printf("   BMC:         %s\n", valueOrNA(info.Firmware.BMC))
	if info.Firmware.HMC != "" {
		fmt.Printf("   HMC:         %s\n", info.Firmware.HMC)
	}
	if info.Firmware.Microcode != "" {
		fmt.Printf("   Microcode:   %s\n", info.Firmware.Microcode)
	}
	if info.Firmware.CPLDMB != "" {
		fmt.Printf("   CPLD_MB:     %s\n", info.Firmware.CPLDMB)
	}
	if info.Firmware.CPLDBP != "" {
		fmt.Printf("   CPLD_BP:     %s\n", info.Firmware.CPLDBP)
	}
	if info.Firmware.CPLD != "" {
		fmt.Printf("   CPLD:        %s\n", info.Firmware.CPLD)
	}
	if info.Firmware.Retimer != "" {
		fmt.Printf("   Retimer:     %s\n", info.Firmware.Retimer)
	}
	if info.Firmware.NVSwitch != "" {
		fmt.Printf("   NVSwitch:    %s\n", info.Firmware.NVSwitch)
	}
	if info.Firmware.PCIESwitch != "" {
		fmt.Printf("   PCIESwitch:  %s\n", info.Firmware.PCIESwitch)
	}
	if info.Firmware.EROT != "" {
		fmt.Printf("   ERoT:        %s\n", info.Firmware.EROT)
	}

	// 硬件统计
	fmt.Println("\n📊 硬件统计:")
	fmt.Printf("   CPU:    %d 颗\n", len(info.CPUs))
	for i, cpu := range info.CPUs {
		fmt.Printf("     [%d] %s (%d 核 / %d 线程)\n", i+1, cpu.Model, cpu.Cores, cpu.Threads)
	}

	fmt.Printf("   内存:   %d 条, 总计 %.0f GB\n", info.Memory.DimmCount, info.Memory.TotalCapacityGB)
	for i, d := range info.Memory.Dimms {
		fmt.Printf("     [%d] %s: %.0f GB", i+1, valueOrNA(d.Slot), d.CapacityGB)
		if d.MemoryType != "" {
			fmt.Printf(" %s", d.MemoryType)
		}
		if d.SpeedMHz > 0 {
			fmt.Printf(" %d MHz", d.SpeedMHz)
		}
		fmt.Printf(" (SN: %s, PN: %s", valueOrNA(d.SerialNumber), valueOrNA(d.PartNumber))
		if d.Manufacturer != "" {
			fmt.Printf(", %s", d.Manufacturer)
		}
		fmt.Println(")")
	}

	fmt.Printf("   GPU:    %d 块\n", len(info.GPUs))
	for i, gpu := range info.GPUs {
		fmt.Printf("     [%d] %s (SN: %s, FW: %s)\n", i+1, gpu.Name, valueOrNA(gpu.SerialNumber), valueOrNA(gpu.FirmwareVersion))
	}

	if info.NVSwitch.Count > 0 {
		fmt.Printf("   NVSwitch: %d 颗\n", info.NVSwitch.Count)
		for i, s := range info.NVSwitch.Devices {
			fmt.Printf("     [%d] %s (SN: %s, PN: %s, FW: %s)\n", i+1,
				valueOrNA(s.Model), valueOrNA(s.SerialNumber), valueOrNA(s.PartNumber), valueOrNA(s.FirmwareVersion))
		}
	} else if info.NVSwitch.FirmwareVersion != "" {
		fmt.Printf("   NVSwitch 固件: %s\n", info.NVSwitch.FirmwareVersion)
	}
	if info.PCIESwitch.Count > 0 {
		fmt.Printf("   PCIe Switch: %d 个\n", info.PCIESwitch.Count)
		for i, s := range info.PCIESwitch.Devices {
			fmt.Printf("     [%d] %s / %s (SN: %s, PN: %s, FW: %s)\n", i+1,
				valueOrNA(s.Name), valueOrNA(s.Model), valueOrNA(s.SerialNumber),
				valueOrNA(s.PartNumber), valueOrNA(s.FirmwareVersion))
		}
	} else if info.PCIESwitch.FirmwareVersion != "" {
		fmt.Printf("   PCIESwitch 固件: %s\n", info.PCIESwitch.FirmwareVersion)
	}

	fmt.Printf("   硬盘:   %d 块\n", len(info.Drives))
	for i, d := range info.Drives {
		fmt.Printf("     [%d] %s (SN: %s, FW: %s", i+1, valueOrNA(d.Model), valueOrNA(d.SerialNumber), valueOrNA(d.FirmwareVersion))
		if d.CapacityGB > 0 {
			fmt.Printf(", %.0f GB", d.CapacityGB)
		}
		if d.Protocol != "" {
			fmt.Printf(", %s", d.Protocol)
		}
		fmt.Println(")")
	}

	fmt.Printf("   网卡:   %d 块\n", len(info.NICs))
	for i, nic := range info.NICs {
		fmt.Printf("     [%d] %s", i+1, valueOrNA(nic.Model))
		if nic.Name != "" {
			fmt.Printf(" @%s", nic.Name)
		}
		fmt.Printf(" (SN: %s, PN: %s", valueOrNA(nic.SerialNumber), valueOrNA(nic.PartNumber))
		if nic.Manufacturer != "" {
			fmt.Printf(", %s", nic.Manufacturer)
		}
		fmt.Println(")")
	}

	// 传感器状态
	if len(info.Sensors.Temperatures) > 0 || len(info.Sensors.Fans) > 0 || len(info.Sensors.PSUs) > 0 {
		fmt.Println("\n🌡️  传感器状态:")
		abnormal := false

		if len(info.Sensors.Temperatures) > 0 {
			fmt.Println("   温度:")
			for _, t := range info.Sensors.Temperatures {
				status := "✅"
				if t.Status == "Warning" || t.Status == "Critical" {
					status = "🔴"
					abnormal = true
				} else if t.UpperCritical > 0 && t.Reading >= t.UpperCritical {
					status = "🔴"
					abnormal = true
				} else if t.UpperCaution > 0 && t.Reading >= t.UpperCaution {
					status = "🟡"
					abnormal = true
				}
				fmt.Printf("     %s %s: %.1f°C", status, t.Name, t.Reading)
				if t.UpperCritical > 0 {
					fmt.Printf(" (临界: %.0f°C)", t.UpperCritical)
				}
				fmt.Println()
			}
		}

		if len(info.Sensors.Fans) > 0 {
			fmt.Println("   风扇:")
			for _, f := range info.Sensors.Fans {
				status := "✅"
				if f.Status == "Warning" || f.Status == "Critical" {
					status = "🔴"
					abnormal = true
				}
				fmt.Printf("     %s %s: %.0f %s\n", status, f.Name, f.Reading, f.Unit)
			}
		}

		if len(info.Sensors.PSUs) > 0 {
			fmt.Println("   电源:")
			for _, p := range info.Sensors.PSUs {
				status := "✅"
				if p.Status == "Warning" || p.Status == "Critical" {
					status = "🔴"
					abnormal = true
				}
				fmt.Printf("     %s %s: %s", status, p.Name, valueOrNA(p.Status))
				if p.InputVoltage > 0 {
					fmt.Printf(" (输入: %.0fV", p.InputVoltage)
					if p.OutputPower > 0 {
						fmt.Printf(", 输出: %.0fW", p.OutputPower)
					}
					fmt.Print(")")
				}
				fmt.Println()
			}
		}

		if !abnormal {
			fmt.Println("   ✨ 所有传感器状态正常")
		} else {
			fmt.Println("   ⚠️  存在异常传感器，请检查!")
		}
	}

	printPower(&info.Power)

	// 采集结果
	fmt.Println("\n📝 采集结果:")
	hasErr := false
	for _, r := range results {
		if r.Error != nil {
			fmt.Printf("   ❌ %s: %v\n", r.Name, r.Error)
			hasErr = true
		}
	}
	if !hasErr {
		fmt.Println("   ✅ 所有项目采集成功")
	}

	fmt.Println(strings.Repeat("=", 60))
}

func valueOrNA(v string) string {
	if v == "" {
		return "N/A"
	}
	return v
}

// printPower 输出功耗信息摘要
func printPower(p *model.PowerInfo) {
	if p == nil || (p.PresentWatts == 0 && p.LimitWatts == 0 && p.AllowableMaxWatts == 0 && len(p.Domains) == 0) {
		return
	}
	fmt.Println("\n⚡ 功耗:")
	if p.Source != "" {
		fmt.Printf("   当前功耗:   %s (来源: %s)\n", wattsOrNA(p.PresentWatts), p.Source)
	} else {
		fmt.Printf("   当前功耗:   %s\n", wattsOrNA(p.PresentWatts))
	}
	avg := wattsOrNA(p.AverageWatts)
	max := wattsOrNA(p.MaxWatts)
	if p.IntervalMinutes > 0 && (p.AverageWatts > 0 || p.MaxWatts > 0) {
		fmt.Printf("   平均功耗:   %s\n", avg)
		fmt.Printf("   峰值功耗:   %s  (统计窗口: %d 分钟)\n", max, p.IntervalMinutes)
	} else {
		fmt.Printf("   平均功耗:   %s\n", avg)
		fmt.Printf("   峰值功耗:   %s\n", max)
	}
	if p.LimitWatts > 0 {
		fmt.Printf("   功耗上限:   %.0f W", p.LimitWatts)
		if p.AllowableMinWatts > 0 && p.AllowableMaxWatts > 0 {
			fmt.Printf(" (允许范围: %.0f ~ %.0f W", p.AllowableMinWatts, p.AllowableMaxWatts)
			if p.ControlMode != "" {
				fmt.Printf(", 模式: %s", p.ControlMode)
			}
			fmt.Print(")")
		} else if p.ControlMode != "" {
			fmt.Printf(" (模式: %s)", p.ControlMode)
		}
		fmt.Println()
	} else if p.AllowableMaxWatts > 0 {
		fmt.Printf("   额定上限:   %.0f W\n", p.AllowableMaxWatts)
	}
	if len(p.Domains) > 1 {
		fmt.Println("   功耗域明细:")
		for _, d := range p.Domains {
			fmt.Printf("     - %s: %s\n", d.Name, wattsOrNA(d.PresentWatts))
		}
	}
}

// wattsOrNA 功耗值为 0 时显示 N/A
func wattsOrNA(w float64) string {
	if w <= 0 {
		return "N/A"
	}
	return fmt.Sprintf("%.0f W", w)
}
