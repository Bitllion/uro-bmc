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

// collectBoardFromChassis 从 Chassis 资源获取主板信息
func (c *Collector) collectBoardFromChassis() (model.BoardInfo, error) {
	var board model.BoardInfo

	// 优先尝试发现的 Chassis 路径
	for _, path := range c.chassisPaths {
		var chassis struct {
			ChassisType  string `json:"ChassisType"`
			Model        string `json:"Model"`
			SerialNumber string `json:"SerialNumber"`
			Manufacturer string `json:"Manufacturer"`
			PartNumber   string `json:"PartNumber"`
			SKU          string `json:"SKU"`
			Links        struct {
				ComputerSystems []struct {
					OdataID string `json:"@odata.id"`
				} `json:"ComputerSystems"`
			} `json:"Links"`
		}
		if err := c.client.TryGet(path, &chassis); err == nil {
			if chassis.Model != "" || chassis.SerialNumber != "" {
				board.Model = chassis.Model
				board.SerialNumber = chassis.SerialNumber
				if board.Model == "" {
					board.Model = chassis.PartNumber
				}
				return board, nil
			}
		}
	}

	// 回退：尝试多个常见的硬编码 Chassis ID
	chassisPaths := []string{
		"/redfish/v1/Chassis/1",
		"/redfish/v1/Chassis/System.Embedded.1",
		"/redfish/v1/Chassis/Chassis-1",
	}

	for _, path := range chassisPaths {
		var chassis struct {
			ChassisType  string `json:"ChassisType"`
			Model        string `json:"Model"`
			SerialNumber string `json:"SerialNumber"`
			Manufacturer string `json:"Manufacturer"`
			PartNumber   string `json:"PartNumber"`
			SKU          string `json:"SKU"`
			// 部分 BMC 将主板信息放在 Links 中
			Links struct {
				ComputerSystems []struct {
					OdataID string `json:"@odata.id"`
				} `json:"ComputerSystems"`
			} `json:"Links"`
		}
		if err := c.client.TryGet(path, &chassis); err == nil {
			if chassis.Model != "" || chassis.SerialNumber != "" {
				board.Model = chassis.Model
				board.SerialNumber = chassis.SerialNumber
				if board.Model == "" {
					board.Model = chassis.PartNumber
				}
				return board, nil
			}
		}
	}

	// 回退：尝试从 Chassis 集合中查找
	members, err := c.client.GetMembers("/redfish/v1/Chassis")
	if err != nil {
		return board, err
	}
	for _, uri := range members {
		var chassis struct {
			ChassisType  string `json:"ChassisType"`
			Model        string `json:"Model"`
			SerialNumber string `json:"SerialNumber"`
		}
		if err := c.client.TryGet(uri, &chassis); err == nil {
			if chassis.Model != "" || chassis.SerialNumber != "" {
				board.Model = chassis.Model
				board.SerialNumber = chassis.SerialNumber
				return board, nil
			}
		}
	}
	return board, fmt.Errorf("未找到主板信息")
}
