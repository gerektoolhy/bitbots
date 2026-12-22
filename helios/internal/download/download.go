package download

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"helios/internal/curlcmd"
	"helios/internal/solis"
)

type Options struct {
	OutDir     string
	StartDay   string
	EndDay     string
	Pause      time.Duration
	MaxRetries int
}

type Result struct {
	PlantName string
	PlantDir  string
	Saved     int
	Skipped   int
	Failed    []string
}

func Run(req *curlcmd.Request, opt Options) (*Result, error) {
	if opt.OutDir == "" {
		opt.OutDir = "data"
	}
	if opt.Pause == 0 {
		opt.Pause = 250 * time.Millisecond
	}
	if opt.MaxRetries == 0 {
		opt.MaxRetries = 3
	}

	client, body, err := solis.NewClient(req)
	if err != nil {
		return nil, err
	}
	if !strings.Contains(req.URL, "/chart/station/day") {
		return nil, fmt.Errorf("this version expects a plant day chart curl (.../chart/station/day/...), got %s", req.URL)
	}

	fmt.Println("Testing session with a freshly signed copy of the pasted request...")
	testBody, err := refreshTemplateBody(body, client)
	if err != nil {
		return nil, err
	}
	env, err := client.TestChart(req.URL, testBody)
	if err != nil {
		return nil, err
	}
	if err := env.Err(); err != nil {
		return nil, fmt.Errorf("session test failed: %w", err)
	}
	fmt.Println("Session is valid.")

	stationID := stringField(body, "id")
	if stationID == "" {
		return nil, fmt.Errorf("curl body is missing plant id")
	}
	station, detailRaw, err := client.StationDetail(stationID)
	if err != nil {
		return nil, fmt.Errorf("could not read plant details: %w", err)
	}

	plantDir := PlantDir(opt.OutDir, station.Name)
	if err := os.MkdirAll(plantDir, 0o755); err != nil {
		return nil, err
	}
	if err := RemovePartials(plantDir); err != nil {
		return nil, err
	}
	if err := WriteJSON(filepath.Join(plantDir, "plant.json"), detailRaw); err != nil {
		return nil, err
	}

	loc := time.FixedZone("plant", station.TimeZone*3600)
	today := time.Now().In(loc).Format("2006-01-02")
	end := opt.EndDay
	if end == "" {
		end = today
	}
	start := opt.StartDay
	if start == "" {
		start = station.FirstGenerateDay
	}
	if start == "" {
		start = end
	}
	if start > end {
		return nil, fmt.Errorf("start day %s is after end day %s", start, end)
	}

	fmt.Printf("Plant: %s\n", station.Name)
	fmt.Printf("Saving to: %s\n", plantDir)
	fmt.Printf("Downloading %s back to %s\n", end, start)

	result := &Result{PlantName: station.Name, PlantDir: plantDir}
	emptyStreak := 0
	for day := end; day >= start; day = previousDay(day) {
		path := DayFile(plantDir, day)
		refreshToday := day == today
		// Keep complete days that already contain chart points. Retry empty
		// files: SolisCloud sometimes returns a successful empty payload.
		if !refreshToday && CompleteDayFile(path) && fileHasSeries(path) {
			result.Skipped++
			emptyStreak = 0
			fmt.Printf("skip  %s\n", day)
			continue
		}

		var lastErr error
		var dayEnv *solis.Envelope
		for attempt := 1; attempt <= opt.MaxRetries; attempt++ {
			dayEnv, lastErr = client.StationDay(req.URL, body, day)
			if lastErr == nil {
				lastErr = dayEnv.Err()
			}
			if lastErr == nil {
				break
			}
			fmt.Printf("retry %s (%d/%d): %v\n", day, attempt, opt.MaxRetries, lastErr)
			time.Sleep(time.Duration(attempt) * time.Second)
		}
		if lastErr != nil {
			result.Failed = append(result.Failed, day)
			fmt.Printf("fail  %s: %v\n", day, lastErr)
			if isAuthError(lastErr) {
				return result, lastErr
			}
			continue
		}
		if err := WriteJSON(path, dayEnv.Raw); err != nil {
			return result, err
		}
		result.Saved++
		if dayEnv.HasDaySeries() {
			emptyStreak = 0
			fmt.Printf("saved %s\n", day)
		} else {
			emptyStreak++
			fmt.Printf("empty %s\n", day)
		}

		// If the plant start date was unknown, stop after a quiet stretch.
		if opt.StartDay == "" && station.FirstGenerateDay == "" && emptyStreak >= 21 {
			fmt.Println("No chart data for 21 consecutive days; stopping.")
			break
		}
		time.Sleep(opt.Pause)
	}
	return result, nil
}

func refreshTemplateBody(body map[string]any, client *solis.Client) (string, error) {
	clone := map[string]any{}
	for k, v := range body {
		clone[k] = v
	}
	clone["localTime"] = time.Now().UnixMilli()
	raw, err := json.Marshal(clone)
	return string(raw), err
}

func previousDay(day string) string {
	t, err := time.Parse("2006-01-02", day)
	if err != nil {
		return day
	}
	return t.AddDate(0, 0, -1).Format("2006-01-02")
}

func stringField(body map[string]any, key string) string {
	v, ok := body[key]
	if !ok {
		return ""
	}
	switch t := v.(type) {
	case string:
		return t
	default:
		return fmt.Sprint(t)
	}
}

func fileHasSeries(path string) bool {
	raw, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	var env solis.Envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return false
	}
	env.Raw = raw
	if len(env.Data) == 0 {
		var wrap struct {
			Data json.RawMessage `json:"data"`
		}
		_ = json.Unmarshal(raw, &wrap)
		env.Data = wrap.Data
	}
	return env.HasDaySeries()
}

func isAuthError(err error) bool {
	if err == nil {
		return false
	}
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "session rejected") || strings.Contains(s, "login") || strings.Contains(s, "unauthorized")
}
