package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"uro-bmc/pkg/client"
	"uro-bmc/pkg/collector"
	"uro-bmc/pkg/output"
)

const (
	defaultUsername = "admin"
	defaultPassword = "shixun908"
	defaultHost     = "192.168.1.135"
)

func main() {
	// 命令行参数
	host := flag.String("host", defaultHost, "BMC IP 地址或主机名")
	username := flag.String("user", defaultUsername, "BMC 认证用户名")
	password := flag.String("pass", defaultPassword, "BMC 认证密码")
	outputDir := flag.String("output", ".", "JSON 输出目录")
	hostsFile := flag.String("hosts", "", "批量采集：主机 IP 列表文件（每行一个 IP）")
	flag.Parse()

	fmt.Println("╔══════════════════════════════════════════════════════════╗")
	fmt.Println("║       B300 服务器硬件信息批量采集工具 v1.0.0             ║")
	fmt.Println("╚══════════════════════════════════════════════════════════╝")

	// 确定目标主机列表
	hosts := []string{*host}
	if *hostsFile != "" {
		var err error
		hosts, err = readHostsFile(*hostsFile)
		if err != nil {
			fmt.Fprintf(os.Stderr, "❌ 读取主机列表文件失败: %v\n", err)
			os.Exit(1)
		}
	}

	totalStart := time.Now()
	for i, h := range hosts {
		if len(hosts) > 1 {
			fmt.Printf("\n[%d/%d] 正在采集服务器: %s\n", i+1, len(hosts), h)
		}
		err := collectOne(h, *username, *password, *outputDir)
		if err != nil {
			fmt.Fprintf(os.Stderr, "❌ 采集 %s 失败: %v\n", h, err)
			if len(hosts) == 1 {
				os.Exit(1)
			}
		}
	}

	elapsed := time.Since(totalStart)
	fmt.Printf("\n⏱️  总耗时: %s\n", elapsed.Round(time.Millisecond))
}

// collectOne 对单台服务器执行采集
func collectOne(host, username, password, outputDir string) error {
	start := time.Now()

	fmt.Printf("🔗 连接 BMC: %s\n", host)

	// 创建 Redfish 客户端
	rc := client.New(host, username, password)

	// 连通性检查：尝试获取 ServiceRoot
	var root struct {
		RedfishVersion string `json:"RedfishVersion"`
	}
	if err := rc.Get("/redfish/v1", &root); err != nil {
		return fmt.Errorf("无法连接 BMC %s: %w", host, err)
	}
	fmt.Printf("✅ 连接成功 (Redfish v%s)\n", root.RedfishVersion)

	// 创建 AMI Web API 客户端（用于 Redfish 缺失数据的回退采集，如 CPLD/内存详情）
	ami := client.NewAMIWeb(host, username, password)
	defer ami.Close()

	// 创建采集器并执行
	col := collector.New(rc)
	col.SetAMIClient(ami)
	fmt.Println("\n📡 开始采集硬件信息...")

	info, results := col.CollectAll()

	// 控制台输出摘要
	output.PrintSummary(info, results)

	// 保存 JSON 文件
	filename, err := output.SaveJSON(info, outputDir)
	if err != nil {
		return fmt.Errorf("保存 JSON 文件失败: %w", err)
	}
	fmt.Printf("💾 JSON 文件已保存: %s\n", filename)

	elapsed := time.Since(start)
	fmt.Printf("⏱️  单机采集耗时: %s\n", elapsed.Round(time.Millisecond))

	return nil
}

// readHostsFile 从文件读取主机列表（每行一个 IP）
func readHostsFile(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var hosts []string
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") {
			hosts = append(hosts, line)
		}
	}
	if len(hosts) == 0 {
		return nil, fmt.Errorf("主机列表文件为空")
	}
	return hosts, nil
}
