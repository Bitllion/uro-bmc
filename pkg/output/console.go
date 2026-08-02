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

	// 主板/底板信息
	if info.Board.Model != "" {
		fmt.Printf("\n🖥️  主板/底板:\n")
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
	if len(info.Memory.Dimms) > 0 {
		first := info.Memory.Dimms[0]
		fmt.Printf("     频率: %d MHz, 型号: %s\n", first.SpeedMHz, valueOrNA(first.PartNumber))
	}

	fmt.Printf("   GPU:    %d 块\n", len(info.GPUs))
	for i, gpu := range info.GPUs {
		fmt.Printf("     [%d] %s (SN: %s, FW: %s)\n", i+1, gpu.Name, valueOrNA(gpu.SerialNumber), valueOrNA(gpu.FirmwareVersion))
	}

	if info.NVSwitch.FirmwareVersion != "" {
		fmt.Printf("   NVSwitch 固件: %s\n", info.NVSwitch.FirmwareVersion)
	}
	if info.PCIESwitch.FirmwareVersion != "" {
		fmt.Printf("   PCIESwitch 固件: %s\n", info.PCIESwitch.FirmwareVersion)
	}

	fmt.Printf("   硬盘:   %d 块\n", len(info.Drives))
	for i, d := range info.Drives {
		fmt.Printf("     [%d] %s (SN: %s", i+1, valueOrNA(d.Model), valueOrNA(d.SerialNumber))
		if d.CapacityGB > 0 {
			fmt.Printf(", %.0f GB", d.CapacityGB)
		}
		fmt.Println(")")
	}

	fmt.Printf("   网卡:   %d 块\n", len(info.NICs))
	for i, nic := range info.NICs {
		fmt.Printf("     [%d] %s (SN: %s, PN: %s)\n", i+1, valueOrNA(nic.Model), valueOrNA(nic.SerialNumber), valueOrNA(nic.PartNumber))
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
