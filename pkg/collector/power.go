package collector

import (
	"strings"
	"sync"

	"uro-bmc/pkg/model"
)

// wattsSentinel 为 BMC 表示"未设置"上限时常见的哨兵值（0xFFFFFFFF）
const wattsSentinel = 4294967295

// collectPower 采集服务器功耗信息
// 优先使用旧版 Chassis/Power（含 PowerMetrics 平均/峰值），
// 回退到新版 Chassis/EnvironmentMetrics（HGX/NVIDIA 平台，仅当前功耗 + 功耗上限）。
// 遍历所有 Chassis，选取当前功耗最大的功耗域作为整机代表值。
func (c *Collector) collectPower() (model.PowerInfo, error) {
	var info model.PowerInfo

	// 探测路径 = 已发现的 Chassis + 常见的整机/整托盘聚合 Chassis 候选
	// （HGX_Chassis_0 承载 TotalHSC 整托盘功耗，但常不被 FirmwareInventory 发现）
	paths := c.powerChassisPaths()

	domains := make([]model.PowerDomain, len(paths))
	found := make([]bool, len(paths))
	sem := make(chan struct{}, 8) // 限制并发，避免压垮 BMC
	var wg sync.WaitGroup
	for i, chassisURI := range paths {
		wg.Add(1)
		go func(idx int, uri string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			domains[idx], found[idx] = c.collectChassisPower(uri)
		}(i, chassisURI)
	}
	wg.Wait()

	// 汇总有效功耗域，并选取当前功耗最大的域作为整机代表
	primaryIdx := -1
	for i := range domains {
		if !found[i] {
			continue
		}
		info.Domains = append(info.Domains, domains[i])
		if primaryIdx == -1 || domains[i].PresentWatts > domains[primaryIdx].PresentWatts {
			primaryIdx = i
		}
	}

	if primaryIdx >= 0 {
		p := domains[primaryIdx]
		info.PresentWatts = p.PresentWatts
		info.AverageWatts = p.AverageWatts
		info.MaxWatts = p.MaxWatts
		info.MinWatts = p.MinWatts
		info.IntervalMinutes = p.IntervalMinutes
		info.LimitWatts = p.LimitWatts
		info.AllowableMaxWatts = p.AllowableMaxWatts
		info.AllowableMinWatts = p.AllowableMinWatts
		info.ControlMode = p.ControlMode
		info.Source = p.Name
	}

	return info, nil
}

// powerChassisPaths 返回功耗探测路径：已发现的 Chassis 加上常见的整机/整托盘聚合 Chassis 候选
// （聚合 Chassis 如 HGX_Chassis_0 常不被资源发现流程覆盖，但承载整托盘总功耗）
func (c *Collector) powerChassisPaths() []string {
	seen := make(map[string]bool)
	var paths []string
	add := func(uri string) {
		if uri == "" || seen[uri] {
			return
		}
		seen[uri] = true
		paths = append(paths, uri)
	}
	for _, p := range c.chassisPaths {
		add(p)
	}
	for _, cand := range []string{
		"/redfish/v1/Chassis/HGX_Chassis_0",
		"/redfish/v1/Chassis/HGX_Chassis_1",
	} {
		add(cand)
	}
	return paths
}

// collectChassisPower 采集单个 Chassis 的功耗读数，返回功耗域及是否有有效数据
func (c *Collector) collectChassisPower(chassisURI string) (model.PowerDomain, bool) {
	d := model.PowerDomain{Name: chassisShortName(chassisURI)}

	// 方式1：旧版 Power 资源（PowerControl + PowerMetrics 平均/峰值 + PowerLimit）
	var legacy struct {
		PowerControl []struct {
			PowerConsumedWatts float64 `json:"PowerConsumedWatts"`
			PowerMetrics       struct {
				IntervalInMin        int     `json:"IntervalInMin"`
				MinConsumedWatts     float64 `json:"MinConsumedWatts"`
				MaxConsumedWatts     float64 `json:"MaxConsumedWatts"`
				AverageConsumedWatts float64 `json:"AverageConsumedWatts"`
			} `json:"PowerMetrics"`
			PowerLimit struct {
				LimitInWatts float64 `json:"LimitInWatts"`
			} `json:"PowerLimit"`
		} `json:"PowerControl"`
	}
	for _, path := range []string{chassisURI + "/Power", chassisURI + "/Power#1"} {
		if err := c.client.TryGet(path, &legacy); err == nil && len(legacy.PowerControl) > 0 {
			pc := legacy.PowerControl[0]
			d.PresentWatts = pc.PowerConsumedWatts
			d.AverageWatts = pc.PowerMetrics.AverageConsumedWatts
			d.MaxWatts = pc.PowerMetrics.MaxConsumedWatts
			d.MinWatts = pc.PowerMetrics.MinConsumedWatts
			d.IntervalMinutes = pc.PowerMetrics.IntervalInMin
			d.LimitWatts = sanitizeWatts(pc.PowerLimit.LimitInWatts)
			if d.PresentWatts > 0 || d.AverageWatts > 0 || d.MaxWatts > 0 {
				return d, true
			}
		}
	}

	// 方式2：新版 EnvironmentMetrics（HGX/NVIDIA 平台，仅当前功耗 + 功耗上限阈值）
	var env struct {
		PowerWatts struct {
			Reading float64 `json:"Reading"`
		} `json:"PowerWatts"`
		PowerLimitWatts struct {
			SetPoint        float64 `json:"SetPoint"`
			DefaultSetPoint float64 `json:"DefaultSetPoint"`
			AllowableMax    float64 `json:"AllowableMax"`
			AllowableMin    float64 `json:"AllowableMin"`
			ControlMode     string  `json:"ControlMode"`
		} `json:"PowerLimitWatts"`
	}
	if err := c.client.TryGet(chassisURI+"/EnvironmentMetrics", &env); err == nil {
		if env.PowerWatts.Reading > 0 {
			d.PresentWatts = env.PowerWatts.Reading
		}
		d.LimitWatts = sanitizeWatts(env.PowerLimitWatts.SetPoint)
		if d.LimitWatts == 0 {
			// SetPoint 未设置（哨兵值）时回退到默认设定
			d.LimitWatts = sanitizeWatts(env.PowerLimitWatts.DefaultSetPoint)
		}
		d.AllowableMaxWatts = sanitizeWatts(env.PowerLimitWatts.AllowableMax)
		d.AllowableMinWatts = sanitizeWatts(env.PowerLimitWatts.AllowableMin)
		d.ControlMode = env.PowerLimitWatts.ControlMode
		if d.PresentWatts > 0 || d.LimitWatts > 0 || d.AllowableMaxWatts > 0 {
			return d, true
		}
	}

	return d, false
}

// sanitizeWatts 过滤无效功耗值（负数、哨兵值），返回 0 表示不可用
func sanitizeWatts(w float64) float64 {
	if w <= 0 || w >= wattsSentinel {
		return 0
	}
	return w
}

// chassisShortName 取 Chassis URI 的末段作为可读名称
func chassisShortName(uri string) string {
	uri = strings.TrimRight(uri, "/")
	if idx := strings.LastIndex(uri, "/"); idx >= 0 {
		return uri[idx+1:]
	}
	return uri
}
