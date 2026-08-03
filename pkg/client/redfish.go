package client

import (
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// RedfishClient 是 Redfish API 的 HTTP 客户端
type RedfishClient struct {
	baseURL    string
	username   string
	password   string
	httpClient *http.Client

	// GET 响应缓存：一次性采集工具，同一路径多次请求直接复用结果
	cacheMu sync.Mutex
	cache   map[string]*cachedResponse

	// 全局并发限制：HGX BMC 代理路径响应慢，并发过高会导致大量超时
	sem chan struct{}
}

type cachedResponse struct {
	body       []byte
	statusCode int
	err        error
}

// New 创建一个新的 RedfishClient
func New(host, username, password string) *RedfishClient {
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: true,
		},
		MaxIdleConnsPerHost: 16,
	}
	return &RedfishClient{
		baseURL:  fmt.Sprintf("https://%s", host),
		username: username,
		password: password,
		httpClient: &http.Client{
			Timeout:   30 * time.Second,
			Transport: transport,
		},
		cache: make(map[string]*cachedResponse),
		sem:   make(chan struct{}, 4),
	}
}

// doGet 执行带缓存的 GET 请求，返回响应体、状态码和网络错误
// 成功响应和 HTTP 错误状态会被缓存；网络错误（超时等）不缓存，下次调用重新请求
func (c *RedfishClient) doGet(path string) ([]byte, int, error) {
	c.cacheMu.Lock()
	if cr, ok := c.cache[path]; ok {
		c.cacheMu.Unlock()
		return cr.body, cr.statusCode, cr.err
	}
	c.cacheMu.Unlock()

	// 限制并发，排队期间可能已被其他 goroutine 填充缓存，获取后再检查一次
	c.sem <- struct{}{}
	defer func() { <-c.sem }()

	c.cacheMu.Lock()
	if cr, ok := c.cache[path]; ok {
		c.cacheMu.Unlock()
		return cr.body, cr.statusCode, cr.err
	}
	c.cacheMu.Unlock()

	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		body, status, err := c.fetch(path)
		if err == nil {
			c.storeCache(path, body, status, nil)
			return body, status, nil
		}
		lastErr = err
	}
	// 网络错误不写入缓存，避免瞬时过载导致的失败被永久复用
	return nil, 0, lastErr
}

// fetch 执行单次 HTTP GET
func (c *RedfishClient) fetch(path string) ([]byte, int, error) {
	url := c.baseURL + path
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, 0, fmt.Errorf("创建请求失败 %s: %w", path, err)
	}
	req.SetBasicAuth(c.username, c.password)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("请求 %s 失败: %w", path, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp.StatusCode, fmt.Errorf("读取响应 %s 失败: %w", path, err)
	}
	return body, resp.StatusCode, nil
}

func (c *RedfishClient) storeCache(path string, body []byte, status int, err error) {
	c.cacheMu.Lock()
	c.cache[path] = &cachedResponse{body: body, statusCode: status, err: err}
	c.cacheMu.Unlock()
}

// Get 发送 GET 请求并将响应 JSON 解析到 result 中
func (c *RedfishClient) Get(path string, result interface{}) error {
	body, status, err := c.doGet(path)
	if err != nil {
		return err
	}
	if status >= 400 {
		return fmt.Errorf("请求 %s 返回 HTTP %d: %s", path, status, truncate(string(body), 200))
	}
	if result != nil && len(body) > 0 {
		if err := json.Unmarshal(body, result); err != nil {
			return fmt.Errorf("解析 JSON %s 失败: %w", path, err)
		}
	}
	return nil
}

// GetRaw 发送 GET 请求并返回原始 JSON 字节
func (c *RedfishClient) GetRaw(path string) ([]byte, error) {
	body, status, err := c.doGet(path)
	if err != nil {
		return nil, err
	}
	if status >= 400 {
		return nil, fmt.Errorf("请求 %s 返回 HTTP %d: %s", path, status, truncate(string(body), 200))
	}
	return body, nil
}

// GetMembers 获取 Redfish 集合中所有成员的 URI 列表
func (c *RedfishClient) GetMembers(path string) ([]string, error) {
	var uris []string
	seen := make(map[string]bool)
	next := path

	// 集合可能分页返回（Members@odata.nextLink），需逐页跟进直到取完
	// 上限保护，避免 BMC 返回自引用 nextLink 时死循环
	for page := 0; next != "" && page < 20; page++ {
		var collection struct {
			Members []struct {
				OdataID string `json:"@odata.id"`
			} `json:"Members"`
			NextLink string `json:"Members@odata.nextLink"`
		}
		if err := c.Get(next, &collection); err != nil {
			// 首页失败视为集合不可用；后续页失败则返回已取到的部分
			if page == 0 {
				return nil, err
			}
			break
		}
		for _, m := range collection.Members {
			if m.OdataID != "" && !seen[m.OdataID] {
				seen[m.OdataID] = true
				uris = append(uris, m.OdataID)
			}
		}
		if collection.NextLink == next {
			break
		}
		next = collection.NextLink
	}
	return uris, nil
}

// TryGet 尝试获取资源，如果资源不存在（404）或请求失败则返回 nil 而非错误
func (c *RedfishClient) TryGet(path string, result interface{}) error {
	body, status, err := c.doGet(path)
	if err != nil {
		return nil
	}
	if status >= 400 {
		return nil
	}
	if result != nil && len(body) > 0 {
		return json.Unmarshal(body, result)
	}
	return nil
}

// GetOemField 尝试从给定路径提取 OEM 字段值（字符串类型）
// 支持嵌套路径如 "Oem/Pegatroncorp/NVSwitch/FirmwareVersion"
func (c *RedfishClient) GetOemField(path string, fieldPath string) (string, error) {
	raw, err := c.GetRaw(path)
	if err != nil {
		return "", err
	}

	var data map[string]interface{}
	if err := json.Unmarshal(raw, &data); err != nil {
		return "", err
	}

	parts := strings.Split(fieldPath, "/")
	var current interface{} = data
	for _, part := range parts {
		m, ok := current.(map[string]interface{})
		if !ok {
			return "", fmt.Errorf("字段 %s 不存在", fieldPath)
		}
		current, ok = m[part]
		if !ok {
			return "", fmt.Errorf("字段 %s 不存在", fieldPath)
		}
	}

	switch v := current.(type) {
	case string:
		return v, nil
	case float64:
		return fmt.Sprintf("%v", v), nil
	default:
		b, _ := json.Marshal(v)
		return string(b), nil
	}
}

func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}
