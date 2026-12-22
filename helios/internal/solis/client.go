package solis

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"helios/internal/curlcmd"
)

type Client struct {
	http     *http.Client
	base     string
	cookie   string
	headers  map[string]string
	language string
	tz       int
}

type Envelope struct {
	Success bool            `json:"success"`
	Code    string          `json:"code"`
	Msg     string          `json:"msg"`
	Data    json.RawMessage `json:"data"`
	Raw     json.RawMessage `json:"-"`
}

type Station struct {
	ID               string
	Name             string
	TimeZone         int
	Money            string
	FirstGenerateDay string
}

type idRequest struct {
	ID            string `json:"id"`
	LocalTime     int64  `json:"localTime"`
	LocalTimeZone int    `json:"localTimeZone"`
	Language      string `json:"language"`
}

func NewClient(req *curlcmd.Request) (*Client, map[string]any, error) {
	var body map[string]any
	if err := json.Unmarshal([]byte(req.Body), &body); err != nil {
		return nil, nil, fmt.Errorf("request body is not JSON: %w", err)
	}
	lang := req.Headers["language"]
	if lang == "" {
		lang = "2"
	}
	tz := 0
	if v, ok := asInt(body["localTimeZone"]); ok {
		tz = v
	} else if v, ok := asInt(body["timeZone"]); ok {
		tz = v
	}
	return &Client{
		http:     &http.Client{Timeout: 45 * time.Second},
		base:     originOf(req.URL),
		cookie:   req.Cookies,
		headers:  req.Headers,
		language: lang,
		tz:       tz,
	}, body, nil
}

func (c *Client) TimeZone() int { return c.tz }

func (c *Client) URL(path string) string {
	return c.base + path
}

func (c *Client) TestChart(rawURL, body string) (*Envelope, error) {
	return c.post(rawURL, body)
}

func (c *Client) StationDetail(stationID string) (*Station, json.RawMessage, error) {
	payload, err := json.Marshal(idRequest{
		ID:            stationID,
		LocalTime:     time.Now().UnixMilli(),
		LocalTimeZone: c.tz,
		Language:      c.language,
	})
	if err != nil {
		return nil, nil, err
	}
	env, err := c.post(c.base+"/api/station/detail", string(payload))
	if err != nil {
		return nil, nil, err
	}
	if err := env.Err(); err != nil {
		return nil, nil, err
	}
	var data map[string]any
	if err := json.Unmarshal(env.Data, &data); err != nil {
		return nil, nil, fmt.Errorf("station detail: %w", err)
	}
	st := &Station{
		ID:    stationID,
		Name:  asString(data["stationName"]),
		Money: asString(data["money"]),
	}
	if v, ok := asInt(data["timeZone"]); ok {
		st.TimeZone = v
	} else {
		st.TimeZone = c.tz
	}
	if day := asString(data["fisGenerateTimeStr"]); day != "" {
		st.FirstGenerateDay = normalizeDay(day)
	} else if day := asString(data["connectTimeStr"]); day != "" {
		st.FirstGenerateDay = normalizeDay(day)
	}
	if st.Name == "" {
		st.Name = stationID
	}
	return st, env.Raw, nil
}

func (c *Client) StationDay(chartURL string, template map[string]any, day string) (*Envelope, error) {
	return c.stationChart(chartURL, template, "time", day)
}

func (c *Client) StationMonth(chartURL string, template map[string]any, month string) (*Envelope, error) {
	return c.stationChart(chartURL, template, "month", month)
}

func (c *Client) StationYear(chartURL string, template map[string]any, year string) (*Envelope, error) {
	return c.stationChart(chartURL, template, "year", year)
}

func (c *Client) stationChart(chartURL string, template map[string]any, periodKey, periodValue string) (*Envelope, error) {
	id := asString(template["id"])
	if id == "" {
		return nil, fmt.Errorf("curl body is missing station id")
	}
	money := asString(template["money"])
	if money == "" {
		money = "EUR"
	}
	tz := c.tz
	if v, ok := asInt(template["timeZone"]); ok {
		tz = v
	}
	version := 1
	if v, ok := asInt(template["version"]); ok {
		version = v
	}
	payload, err := json.Marshal(map[string]any{
		"id":            id,
		"money":         money,
		"timeZone":      tz,
		periodKey:       periodValue,
		"version":       version,
		"localTime":     time.Now().UnixMilli(),
		"localTimeZone": c.tz,
		"language":      c.language,
	})
	if err != nil {
		return nil, err
	}
	return c.post(chartURL, string(payload))
}

func (e *Envelope) Err() error {
	if e == nil {
		return fmt.Errorf("empty response")
	}
	if e.Success && (e.Code == "" || e.Code == "0") {
		return nil
	}
	msg := e.Msg
	if msg == "" {
		msg = "request failed"
	}
	if e.Code != "" {
		return fmt.Errorf("%s (code %s)", msg, e.Code)
	}
	return fmt.Errorf("%s", msg)
}

func (e *Envelope) HasDaySeries() bool {
	if e == nil || len(e.Data) == 0 || string(e.Data) == "null" || string(e.Data) == "{}" {
		return false
	}
	var data map[string]any
	if err := json.Unmarshal(e.Data, &data); err != nil {
		return false
	}
	for _, key := range []string{"time", "timeStr", "power"} {
		if list, ok := data[key].([]any); ok && len(list) > 0 {
			return true
		}
	}
	return false
}

func (e *Envelope) HasChartRows() bool {
	if e == nil || len(e.Data) == 0 || string(e.Data) == "null" {
		return false
	}
	var rows []any
	if err := json.Unmarshal(e.Data, &rows); err != nil {
		return false
	}
	return len(rows) > 0
}

func (c *Client) post(rawURL, body string) (*Envelope, error) {
	date := HTTPDate(time.Now())
	md5Header, auth, err := Authorization(http.MethodPost, body, date, rawURL)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(http.MethodPost, rawURL, bytes.NewBufferString(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("Content-Type", "application/json;charset=UTF-8")
	req.Header.Set("Content-MD5", md5Header)
	req.Header.Set("Authorization", auth)
	req.Header.Set("Time", date)
	req.Header.Set("Cookie", c.cookie)
	req.Header.Set("Language", c.language)
	req.Header.Set("Platform", "Web")
	req.Header.Set("X-Cloud-Platform", "GLY")
	copyHeader(req, c.headers, "device-id")
	copyHeader(req, c.headers, "origin")
	copyHeader(req, c.headers, "referer")
	copyHeader(req, c.headers, "user-agent")
	copyHeader(req, c.headers, "x-theme")
	if req.Header.Get("User-Agent") == "" {
		req.Header.Set("User-Agent", "Mozilla/5.0")
	}
	if req.Header.Get("Origin") == "" {
		req.Header.Set("Origin", c.base)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return nil, fmt.Errorf("session rejected (%s); paste a fresh curl command", resp.Status)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %s: %s", resp.Status, truncate(string(raw), 240))
	}
	var env Envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, fmt.Errorf("response is not JSON: %w", err)
	}
	env.Raw = raw
	return &env, nil
}

func copyHeader(req *http.Request, headers map[string]string, name string) {
	if v := headers[name]; v != "" {
		req.Header.Set(name, v)
	}
}

func originOf(rawURL string) string {
	if i := strings.Index(rawURL, "/api/"); i > 0 {
		return rawURL[:i]
	}
	return "https://www.soliscloud.com"
}

func asString(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case float64:
		if t == float64(int64(t)) {
			return fmt.Sprintf("%.0f", t)
		}
		return fmt.Sprintf("%v", t)
	case json.Number:
		return t.String()
	default:
		return ""
	}
}

func asInt(v any) (int, bool) {
	switch t := v.(type) {
	case float64:
		return int(t), true
	case int:
		return t, true
	case json.Number:
		n, err := t.Int64()
		return int(n), err == nil
	case string:
		var n int
		_, err := fmt.Sscanf(t, "%d", &n)
		return n, err == nil
	default:
		return 0, false
	}
}

func normalizeDay(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 10 && s[4] == '-' {
		return s[:10]
	}
	// 30/03/2024
	if len(s) >= 10 && s[2] == '/' && s[5] == '/' {
		return s[6:10] + "-" + s[3:5] + "-" + s[0:2]
	}
	return ""
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
