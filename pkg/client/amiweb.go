package client

import (
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"sync"
	"time"
)

// AMIWebClient 是 AMI MegaRAC BMC Web API（/api/*）的 HTTP 客户端
// 用于获取 Redfish 未暴露的数据（如 CPLD_MB/CPLD_BP 版本、内存条详情）
// 使用 session + CSRF Token 认证，与 Web UI 相同
type AMIWebClient struct {
	baseURL    string
	username   string
	password   string
	httpClient *http.Client

	mu        sync.Mutex
	csrfToken string
	loggedIn  bool
}

// NewAMIWeb 创建一个新的 AMIWebClient
func NewAMIWeb(host, username, password string) *AMIWebClient {
	jar, _ := cookiejar.New(nil)
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: true,
		},
	}
	return &AMIWebClient{
		baseURL:  fmt.Sprintf("https://%s", host),
		username: username,
		password: password,
		httpClient: &http.Client{
			Timeout:   30 * time.Second,
			Transport: transport,
			Jar:       jar,
		},
	}
}

// login 创建 Web 会话并获取 CSRF Token（调用方需持有 mu 锁）
func (c *AMIWebClient) login() error {
	form := url.Values{}
	form.Set("username", c.username)
	form.Set("password", c.password)

	resp, err := c.httpClient.PostForm(c.baseURL+"/api/session", form)
	if err != nil {
		return fmt.Errorf("AMI Web 登录请求失败: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("AMI Web 登录读取响应失败: %w", err)
	}
	if resp.StatusCode >= 400 {
		return fmt.Errorf("AMI Web 登录返回 HTTP %d", resp.StatusCode)
	}

	var session struct {
		CSRFToken string `json:"CSRFToken"`
	}
	if err := json.Unmarshal(body, &session); err != nil || session.CSRFToken == "" {
		return fmt.Errorf("AMI Web 登录未获取到 CSRFToken")
	}
	c.csrfToken = session.CSRFToken
	c.loggedIn = true
	return nil
}

// doGet 执行带认证的 GET 请求（调用方需持有 mu 锁）
func (c *AMIWebClient) doGet(path string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-CSRFTOKEN", c.csrfToken)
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
		return nil, fmt.Errorf("请求 %s 返回 HTTP %d", path, resp.StatusCode)
	}
	return body, nil
}

// Get 发送 GET 请求并将响应 JSON 解析到 result
// 自动登录；会话失效（Invalid API Call）时自动重新登录并重试一次
func (c *AMIWebClient) Get(path string, result interface{}) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.loggedIn {
		if err := c.login(); err != nil {
			return err
		}
	}

	body, err := c.doGet(path)
	if err == nil && isInvalidAPICall(body) {
		// 会话可能已失效，重新登录后重试一次
		c.loggedIn = false
		if err := c.login(); err != nil {
			return err
		}
		body, err = c.doGet(path)
	}
	if err != nil {
		return err
	}
	if isInvalidAPICall(body) {
		return fmt.Errorf("AMI Web API %s 不可用 (Invalid API Call)", path)
	}
	if result != nil && len(body) > 0 {
		if err := json.Unmarshal(body, result); err != nil {
			return fmt.Errorf("解析 JSON %s 失败: %w", path, err)
		}
	}
	return nil
}

// Close 注销 Web 会话（避免占用 BMC 会话槽位）
func (c *AMIWebClient) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.loggedIn {
		return
	}
	req, err := http.NewRequest(http.MethodDelete, c.baseURL+"/api/session", nil)
	if err == nil {
		req.Header.Set("X-CSRFTOKEN", c.csrfToken)
		if resp, err := c.httpClient.Do(req); err == nil {
			resp.Body.Close()
		}
	}
	c.loggedIn = false
}

// isInvalidAPICall 判断响应是否为 AMI 的 "Invalid API Call" 错误
func isInvalidAPICall(body []byte) bool {
	return strings.Contains(string(body), `"Invalid API Call"`)
}
