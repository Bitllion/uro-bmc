package collector

import (
	"sync"

	"uro-bmc/pkg/model"
)

// collectSensors 采集传感器数据（温度、风扇、电源）
func (c *Collector) collectSensors() (model.SensorData, error) {
	var sensors model.SensorData

	// 并行遍历所有 Chassis（HGX 系统可能有 39+ 个），结果按原顺序合并
	partials := make([]model.SensorData, len(c.chassisPaths))
	sem := make(chan struct{}, 8) // 限制并发，避免压垮 BMC
	var wg sync.WaitGroup
	for i, chassisURI := range c.chassisPaths {
		wg.Add(1)
		go func(idx int, uri string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			// 采集温度传感器（含风扇）
			c.collectTemperatures(uri, &partials[idx])
			// 采集风扇
			c.collectFans(uri, &partials[idx])
			// 采集电源
			c.collectPSUs(uri, &partials[idx])
		}(i, chassisURI)
	}
	wg.Wait()

	for _, p := range partials {
		sensors.Temperatures = append(sensors.Temperatures, p.Temperatures...)
		sensors.Fans = append(sensors.Fans, p.Fans...)
		sensors.PSUs = append(sensors.PSUs, p.PSUs...)
	}

	// 如果 Chassis 子资源方式没获取到，尝试 Sensor 集合
	if len(sensors.Temperatures) == 0 {
		c.collectSensorsFromCollection(&sensors)
	}

	return sensors, nil
}

// collectTemperatures 从 Chassis/Thermal 采集温度
func (c *Collector) collectTemperatures(chassisURI string, sensors *model.SensorData) {
	// 尝试 Thermal（旧版 Redfish）
	var thermal struct {
		Temperatures []struct {
			Name                      string  `json:"Name"`
			ReadingCelsius            float64 `json:"ReadingCelsius"`
			UpperThresholdCritical    float64 `json:"UpperThresholdCritical"`
			UpperThresholdNonCritical float64 `json:"UpperThresholdNonCritical"`
			Status                    struct {
				Health string `json:"Health"`
				State  string `json:"State"`
			} `json:"Status"`
		} `json:"Temperatures"`
		Fans []struct {
			Name         string  `json:"Name"`
			Reading      float64 `json:"Reading"`
			ReadingUnits string  `json:"ReadingUnits"`
			Status       struct {
				Health string `json:"Health"`
				State  string `json:"State"`
			} `json:"Status"`
		} `json:"Fans"`
	}

	thermalPaths := []string{
		chassisURI + "/Thermal",
		chassisURI + "/Thermal#1",
	}
	for _, path := range thermalPaths {
		if err := c.client.TryGet(path, &thermal); err == nil {
			for _, t := range thermal.Temperatures {
				sensors.Temperatures = append(sensors.Temperatures, model.SensorReading{
					Name:          t.Name,
					Reading:       t.ReadingCelsius,
					Unit:          "Celsius",
					Status:        t.Status.Health,
					UpperCaution:  t.UpperThresholdNonCritical,
					UpperCritical: t.UpperThresholdCritical,
				})
			}
			for _, f := range thermal.Fans {
				unit := f.ReadingUnits
				if unit == "" {
					unit = "RPM"
				}
				sensors.Fans = append(sensors.Fans, model.FanInfo{
					Name:    f.Name,
					Reading: f.Reading,
					Unit:    unit,
					Status:  f.Status.Health,
				})
			}
			if len(thermal.Temperatures) > 0 || len(thermal.Fans) > 0 {
				return
			}
		}
	}

	// 尝试 Sensors 子集合（新版 Redfish 2020.1+）
	sensorMembers, err := c.client.GetMembers(chassisURI + "/Sensors")
	if err != nil {
		return
	}
	for _, uri := range sensorMembers {
		var sensor struct {
			Name         string  `json:"Name"`
			Reading      float64 `json:"Reading"`
			ReadingUnits string  `json:"ReadingUnits"`
			ReadingType  string  `json:"ReadingType"`
			Thresholds   struct {
				UpperCaution struct {
					Reading float64 `json:"Reading"`
				} `json:"UpperCaution"`
				UpperCritical struct {
					Reading float64 `json:"Reading"`
				} `json:"UpperCritical"`
			} `json:"Thresholds"`
			Status struct {
				Health string `json:"Health"`
				State  string `json:"State"`
			} `json:"Status"`
		}
		if err := c.client.TryGet(uri, &sensor); err != nil {
			continue
		}

		switch sensor.ReadingType {
		case "Temperature":
			sensors.Temperatures = append(sensors.Temperatures, model.SensorReading{
				Name:          sensor.Name,
				Reading:       sensor.Reading,
				Unit:          sensor.ReadingUnits,
				Status:        sensor.Status.Health,
				UpperCaution:  sensor.Thresholds.UpperCaution.Reading,
				UpperCritical: sensor.Thresholds.UpperCritical.Reading,
			})
		case "Rotational":
			sensors.Fans = append(sensors.Fans, model.FanInfo{
				Name:    sensor.Name,
				Reading: sensor.Reading,
				Unit:    sensor.ReadingUnits,
				Status:  sensor.Status.Health,
			})
		}
	}
}

// collectFans 从 Chassis 采集风扇（已在 collectTemperatures 中处理旧版 Thermal）
func (c *Collector) collectFans(chassisURI string, sensors *model.SensorData) {
	// 风扇已在 collectTemperatures 中一并采集（Thermal 子资源包含两者）
	// 这里仅作为补充路径
}

// collectPSUs 从 Chassis/Power 采集电源信息
func (c *Collector) collectPSUs(chassisURI string, sensors *model.SensorData) {
	// 尝试 Power（旧版 Redfish）
	var power struct {
		PowerSupplies []struct {
			Name                 string  `json:"Name"`
			Model                string  `json:"Model"`
			SerialNumber         string  `json:"SerialNumber"`
			Manufacturer         string  `json:"Manufacturer"`
			LineInputVoltage     float64 `json:"LineInputVoltage"`
			LastPowerOutputWatts float64 `json:"LastPowerOutputWatts"`
			Status               struct {
				Health string `json:"Health"`
				State  string `json:"State"`
			} `json:"Status"`
		} `json:"PowerSupplies"`
		Voltages []struct {
			Name         string  `json:"Name"`
			ReadingVolts float64 `json:"ReadingVolts"`
			Status       struct {
				Health string `json:"Health"`
			} `json:"Status"`
		} `json:"Voltages"`
	}

	powerPaths := []string{
		chassisURI + "/Power",
		chassisURI + "/Power#1",
	}
	for _, path := range powerPaths {
		if err := c.client.TryGet(path, &power); err == nil {
			for _, psu := range power.PowerSupplies {
				sensors.PSUs = append(sensors.PSUs, model.PSUInfo{
					Name:         psu.Name,
					Status:       psu.Status.Health,
					InputVoltage: psu.LineInputVoltage,
					OutputPower:  psu.LastPowerOutputWatts,
					Manufacturer: psu.Manufacturer,
					Model:        psu.Model,
					SerialNumber: psu.SerialNumber,
				})
			}
			if len(power.PowerSupplies) > 0 {
				return
			}
		}
	}

	// 尝试 PowerSupply 集合（新版 Redfish）
	psuMembers, err := c.client.GetMembers(chassisURI + "/PowerSubsystem/PowerSupplies")
	if err != nil {
		return
	}
	for _, uri := range psuMembers {
		var psu struct {
			Name         string `json:"Name"`
			Model        string `json:"Model"`
			SerialNumber string `json:"SerialNumber"`
			Manufacturer string `json:"Manufacturer"`
			Status       struct {
				Health string `json:"Health"`
				State  string `json:"State"`
			} `json:"Status"`
		}
		if err := c.client.TryGet(uri, &psu); err != nil {
			continue
		}
		sensors.PSUs = append(sensors.PSUs, model.PSUInfo{
			Name:         psu.Name,
			Status:       psu.Status.Health,
			Manufacturer: psu.Manufacturer,
			Model:        psu.Model,
			SerialNumber: psu.SerialNumber,
		})
	}
}

// collectSensorsFromCollection 从 /redfish/v1/Sensors 全局集合采集
func (c *Collector) collectSensorsFromCollection(sensors *model.SensorData) {
	members, err := c.client.GetMembers("/redfish/v1/Sensors")
	if err != nil {
		return
	}
	for _, uri := range members {
		var sensor struct {
			Name         string  `json:"Name"`
			Reading      float64 `json:"Reading"`
			ReadingUnits string  `json:"ReadingUnits"`
			ReadingType  string  `json:"ReadingType"`
			Status       struct {
				Health string `json:"Health"`
			} `json:"Status"`
		}
		if err := c.client.TryGet(uri, &sensor); err != nil {
			continue
		}
		switch sensor.ReadingType {
		case "Temperature":
			sensors.Temperatures = append(sensors.Temperatures, model.SensorReading{
				Name:    sensor.Name,
				Reading: sensor.Reading,
				Unit:    sensor.ReadingUnits,
				Status:  sensor.Status.Health,
			})
		case "Rotational":
			sensors.Fans = append(sensors.Fans, model.FanInfo{
				Name:    sensor.Name,
				Reading: sensor.Reading,
				Unit:    sensor.ReadingUnits,
				Status:  sensor.Status.Health,
			})
		case "Voltage":
			// 电压传感器暂存在温度字段中（复用 SensorReading）
			sensors.Temperatures = append(sensors.Temperatures, model.SensorReading{
				Name:    sensor.Name,
				Reading: sensor.Reading,
				Unit:    sensor.ReadingUnits,
				Status:  sensor.Status.Health,
			})
		}
	}
}
