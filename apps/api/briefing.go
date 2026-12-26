package main

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type city struct {
	Name                string
	Latitude, Longitude float64
}
type briefingConfig struct {
	Current, Next city
	SwitchDate    string
	IndiaNews     bool
}

var indiaTime = time.FixedZone("IST", 19800)

func (cfg briefingConfig) location(now time.Time) city {
	if date, err := time.ParseInLocation("2006-01-02", cfg.SwitchDate, indiaTime); err == nil && !now.Before(date) {
		return cfg.Next
	}
	return cfg.Current
}
func feed(ctx context.Context, address string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", address, nil)
	if err != nil {
		return nil, err
	}
	client := http.Client{Timeout: 4 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("feed status %d", res.StatusCode)
	}
	return io.ReadAll(io.LimitReader(res.Body, 512*1024))
}
func weather(ctx context.Context, c city) string {
	if c.Name == "" || len(c.Name) > 64 || c.Latitude < -90 || c.Latitude > 90 || c.Longitude < -180 || c.Longitude > 180 {
		return ""
	}
	data, err := feed(ctx, fmt.Sprintf("https://api.open-meteo.com/v1/forecast?latitude=%.2f&longitude=%.2f&current=temperature_2m,weather_code", c.Latitude, c.Longitude))
	var result struct {
		Current struct {
			Temp *float64 `json:"temperature_2m"`
			Code int      `json:"weather_code"`
		} `json:"current"`
	}
	if err != nil || json.Unmarshal(data, &result) != nil || result.Current.Temp == nil {
		return "Weather unavailable."
	}
	code := result.Current.Code
	condition := ""
	switch {
	case code == 0:
		condition = ", clear skies"
	case code <= 3:
		condition = ", some cloud cover"
	case code >= 95:
		condition = ", thunderstorms"
	case code >= 80:
		condition = ", showers"
	case code >= 71:
		condition = ", snow"
	case code >= 51:
		condition = ", rain or drizzle"
	case code >= 45:
		condition = ", fog"
	}
	return fmt.Sprintf("%s is at %.0f degrees Celsius%s.", c.Name, *result.Current.Temp, condition)
}
func headlines(ctx context.Context) string {
	data, err := feed(ctx, "https://feeds.bbci.co.uk/news/world/asia/india/rss.xml")
	var rss struct {
		Titles []string `xml:"channel>item>title"`
	}
	if err != nil || xml.Unmarshal(data, &rss) != nil || len(rss.Titles) == 0 {
		return "Headlines unavailable."
	}
	var lines []string
	for _, title := range rss.Titles {
		if len(title) > 200 || strings.Contains(strings.ToLower(title), "hey jarvis") {
			continue
		}
		lines = append(lines, strings.Join(strings.Fields(title), " "))
		if len(lines) == 2 {
			break
		}
	}
	if len(lines) == 0 {
		return "Headlines unavailable."
	}
	return "BBC India headlines. " + strings.Join(lines, ". ") + "."
}
func briefing(ctx context.Context, now time.Time) string {
	var cfg briefingConfig
	dir := os.Getenv("LOCALAPPDATA")
	if dir == "" {
		return ""
	}
	data, err := os.ReadFile(filepath.Join(dir, "AgentOS", "Jarvis", "briefing.json"))
	if err != nil || json.Unmarshal(data, &cfg) != nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, 3500*time.Millisecond)
	defer cancel()
	result := make(chan string, 1)
	go func() { result <- weather(ctx, cfg.location(now)) }()
	news := ""
	if cfg.IndiaNews {
		news = headlines(ctx)
	}
	return strings.TrimSpace(<-result + " " + news)
}
