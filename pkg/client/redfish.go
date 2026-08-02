package client

import (
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// RedfishClient 是 Redfish API 的 HTTP 客户端
type RedfishClient struct {
	baseURL    string
	username   string
	password   string
	httpClient *http.Client
}

// New 创建一个新的 RedfishClient
func New(host, username, password string) *RedfishClient {
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: true,
		},
	}
	return &RedfishClient{
		baseURL:  fmt.Sprintf("https://%s", host),
		username: username,
		password: password,
		httpClient: &http.Client{
			Timeout:   30 * time.Second,
			Transport: transport,
		},
	}
}

// Get 发送 GET 请求并将响应 JSON 解析到 result 中
func (c *RedfishClient) Get(path string, result interface{}) error {
	url := c.baseURL + path
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("创建请求失败 %s: %w", path, err)
	}
	req.SetBasicAuth(c.username, c.password)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("请求 %s 失败: %w", path, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("读取响应 %s 失败: %w", path, err)
	}

	if resp.StatusCode >= 400 {
		return fmt.Errorf("请求 %s 返回 HTTP %d: %s", path, resp.StatusCode, truncate(string(body), 200))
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
	url := c.baseURL + path
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("创建请求失败 %s: %w", path, err)
	}
	req.SetBasicAuth(c.username, c.password)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求 %s 失败: %w", path, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("读取响应 %s 失败: %w", path, err)
	}

	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("请求 %s 返回 HTTP %d: %s", path, resp.StatusCode, truncate(string(body), 200))
	}
	return body, nil
}

// GetMembers 获取 Redfish 集合中所有成员的 URI 列表
func (c *RedfishClient) GetMembers(path string) ([]string, error) {
	var collection struct {
		Members []struct {
			OdataID string `json:"@odata.id"`
		} `json:"Members"`
	}
	if err := c.Get(path, &collection); err != nil {
		return nil, err
	}
	uris := make([]string, 0, len(collection.Members))
	for _, m := range collection.Members {
		uris = append(uris, m.OdataID)
	}
	return uris, nil
}

// TryGet 尝试获取资源，如果资源不存在（404）则返回 nil 而非错误
func (c *RedfishClient) TryGet(path string, result interface{}) error {
	url := c.baseURL + path
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil
	}
	req.SetBasicAuth(c.username, c.password)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed {
		return nil
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil
	}

	if resp.StatusCode >= 400 {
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
