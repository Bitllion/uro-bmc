package output

import (
	"encoding/json"
	"fmt"
	"os"

	"uro-bmc/pkg/model"
)

// SaveJSON 将采集结果保存为 JSON 文件
// 文件名格式: <服务器序列号>_<时间戳>.json
func SaveJSON(info *model.ServerInfo, outputDir string) (string, error) {
	timestamp := info.CollectionTime.Format("20060102_150405")
	sn := info.SerialNumber
	if sn == "" {
		sn = "UNKNOWN"
	}
	filename := fmt.Sprintf("%s_%s.json", sn, timestamp)
	if outputDir != "" {
		filename = outputDir + "/" + filename
	}

	data, err := json.MarshalIndent(info, "", "  ")
	if err != nil {
		return "", fmt.Errorf("序列化 JSON 失败: %w", err)
	}

	if err := os.WriteFile(filename, data, 0644); err != nil {
		return "", fmt.Errorf("写入文件失败: %w", err)
	}

	return filename, nil
}
