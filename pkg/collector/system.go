package collector

import (
	"fmt"

	"uro-bmc/pkg/model"
)

// collectSystemInfo 采集服务器基础标识和主板信息
func (c *Collector) collectSystemInfo() (modelName string, serialNumber string, board model.BoardInfo, err error) {
	var system struct {
		Model        string                 `json:"Model"`
		SerialNumber string                 `json:"SerialNumber"`
		Manufacturer string                 `json:"Manufacturer"`
		Oem          map[string]interface{} `json:"Oem"`
	}
	if err = c.client.Get(c.systemPath, &system); err != nil {
		return "", "", board, fmt.Errorf("获取系统信息失败 (%s): %w", c.systemPath, err)
	}
	modelName = system.Model
	// Model 可能为空或 "NA"，回退到 Manufacturer
	if modelName == "" || modelName == "NA" || modelName == "N/A" {
		modelName = system.Manufacturer
	}
	serialNumber = system.SerialNumber

	// 主板信息通常在 Chassis
	board, _ = c.collectBoardFromChassis()

	// 如果 Chassis 没拿到，回退到 System 信息
	if board.Model == "" || board.Model == "NA" {
		if system.Model != "" && system.Model != "NA" {
			board.Model = system.Model
		} else {
			board.Model = system.Manufacturer
		}
	}
	if board.SerialNumber == "" {
		board.SerialNumber = system.SerialNumber
	}

	return modelName, serialNumber, board, nil
}

// collectBoardFromChassis 从 Chassis 资源获取主板/底板信息
func (c *Collector) collectBoardFromChassis() (model.BoardInfo, error) {
	var board model.BoardInfo

	// 优先尝试发现的 Chassis 路径
	for _, path := range c.chassisPaths {
		board = c.tryGetBoardFromChassis(path)
		if board.Model != "" || board.SerialNumber != "" {
			return board, nil
		}
	}

	// 回退：尝试多个常见的 Chassis ID（包括 HGX 特定路径）
	chassisPaths := []string{
		"/redfish/v1/Chassis/HGX_BMC_0",
		"/redfish/v1/Chassis/HGX_Baseboard_0",
		"/redfish/v1/Chassis/BMC_0",
		"/redfish/v1/Chassis/1",
		"/redfish/v1/Chassis/System.Embedded.1",
		"/redfish/v1/Chassis/Chassis-1",
	}

	for _, path := range chassisPaths {
		board = c.tryGetBoardFromChassis(path)
		if board.Model != "" || board.SerialNumber != "" {
			return board, nil
		}
	}

	// 回退：尝试从 Chassis 集合中查找
	members, err := c.client.GetMembers("/redfish/v1/Chassis")
	if err != nil {
		return board, err
	}
	for _, uri := range members {
		board = c.tryGetBoardFromChassis(uri)
		if board.Model != "" || board.SerialNumber != "" {
			return board, nil
		}
	}
	return board, fmt.Errorf("未找到主板/底板信息")
}

// tryGetBoardFromChassis 从单个 Chassis 路径尝试获取底板信息
func (c *Collector) tryGetBoardFromChassis(path string) model.BoardInfo {
	var board model.BoardInfo
	var chassis struct {
		ChassisType  string `json:"ChassisType"`
		Model        string `json:"Model"`
		SerialNumber string `json:"SerialNumber"`
		Manufacturer string `json:"Manufacturer"`
		PartNumber   string `json:"PartNumber"`
		SKU          string `json:"SKU"`
	}
	if err := c.client.TryGet(path, &chassis); err == nil {
		if chassis.Model != "" || chassis.SerialNumber != "" {
			board.Model = chassis.Model
			if board.Model == "" || board.Model == "NA" {
				board.Model = chassis.PartNumber
			}
			if board.Model == "" {
				board.Model = chassis.Manufacturer
			}
			board.SerialNumber = chassis.SerialNumber
			board.PartNumber = chassis.PartNumber
			board.Manufacturer = chassis.Manufacturer
		}
	}
	return board
}
