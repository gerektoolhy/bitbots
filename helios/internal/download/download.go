package download

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"helios/internal/curlcmd"
	"helios/internal/solis"
)

const defaultWorkers = 1

type Options struct {
	OutDir         string
	StartDay       string
	EndDay         string
	Pause          time.Duration
	MaxRetries     int
	MaxBusyRetries int
	BusyWait       time.Duration
	Workers        int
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
	if opt.MaxBusyRetries == 0 {
		opt.MaxBusyRetries = 12
	}
	if opt.BusyWait == 0 {
		opt.BusyWait = 5 * time.Second
	}
	if opt.Workers <= 0 {
		opt.Workers = defaultWorkers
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
	fmt.Printf("Downloading %s back to %s with %d workers\n", end, start, opt.Workers)

	result := &Result{PlantName: station.Name, PlantDir: plantDir}
	var pending []string
	for day := end; day >= start; day = previousDay(day) {
		path := DayFile(plantDir, day)
		refreshToday := day == today
		// Keep complete days that already contain chart points. Retry empty
		// files: SolisCloud sometimes returns a successful empty payload.
		if !refreshToday && CompleteDayFile(path) && fileHasSeries(path) {
			result.Skipped++
			fmt.Printf("skip  %s\n", day)
			continue
		}
		pending = append(pending, day)
	}

	if err := downloadDays(client, req.URL, body, plantDir, pending, opt, result); err != nil {
		sort.Strings(result.Failed)
		return result, err
	}
	sort.Strings(result.Failed)
	return result, nil
}

func downloadDays(client *solis.Client, chartURL string, body map[string]any, plantDir string, days []string, opt Options, result *Result) error {
	if len(days) == 0 {
		return nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	jobs := make(chan string)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var firstErr error
	limiter := &busyLimiter{}

	workers := opt.Workers
	if workers > len(days) {
		workers = len(days)
	}

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for day := range jobs {
				if ctx.Err() != nil {
					continue
				}
				if err := downloadOneDay(client, chartURL, body, plantDir, day, opt, result, &mu, limiter); err != nil {
					if isAuthError(err) || isWriteError(err) {
						mu.Lock()
						if firstErr == nil {
							firstErr = err
						}
						mu.Unlock()
						cancel()
					}
				}
				if opt.Pause > 0 {
					time.Sleep(opt.Pause)
				}
			}
		}()
	}

	for _, day := range days {
		if ctx.Err() != nil {
			break
		}
		jobs <- day
	}
	close(jobs)
	wg.Wait()
	return firstErr
}

func downloadOneDay(client *solis.Client, chartURL string, body map[string]any, plantDir, day string, opt Options, result *Result, mu *sync.Mutex, limiter *busyLimiter) error {
	path := DayFile(plantDir, day)
	var lastErr error
	var dayEnv *solis.Envelope
	normalAttempt := 0
	busyAttempt := 0
	for {
		limiter.wait()
		dayEnv, lastErr = client.StationDay(chartURL, body, day)
		if lastErr == nil {
			lastErr = dayEnv.Err()
		}
		if lastErr == nil {
			break
		}
		if isBusyError(lastErr) {
			busyAttempt++
			if busyAttempt > opt.MaxBusyRetries {
				break
			}
			wait := opt.BusyWait * time.Duration(busyAttempt)
			if wait > 20*time.Second && opt.BusyWait >= time.Second {
				wait = 20 * time.Second
			}
			limiter.delay(wait)
			mu.Lock()
			fmt.Printf("wait  %s: SolisCloud is loading historical data, retrying in %s (%d/%d)\n", day, wait, busyAttempt, opt.MaxBusyRetries)
			mu.Unlock()
			continue
		}
		normalAttempt++
		if normalAttempt >= opt.MaxRetries {
			break
		}
		mu.Lock()
		fmt.Printf("retry %s (%d/%d): %v\n", day, normalAttempt, opt.MaxRetries, lastErr)
		mu.Unlock()
		time.Sleep(time.Duration(normalAttempt) * time.Second)
	}
	if lastErr != nil {
		mu.Lock()
		result.Failed = append(result.Failed, day)
		fmt.Printf("fail  %s: %v\n", day, lastErr)
		mu.Unlock()
		return lastErr
	}
	if err := WriteJSON(path, dayEnv.Raw); err != nil {
		return writeError{err}
	}
	mu.Lock()
	result.Saved++
	if dayEnv.HasDaySeries() {
		fmt.Printf("saved %s\n", day)
	} else {
		fmt.Printf("empty %s\n", day)
	}
	mu.Unlock()
	return nil
}

type writeError struct {
	err error
}

func (e writeError) Error() string { return e.err.Error() }
func (e writeError) Unwrap() error { return e.err }

func isWriteError(err error) bool {
	_, ok := err.(writeError)
	return ok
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

func isBusyError(err error) bool {
	if err == nil {
		return false
	}
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "b0751") || strings.Contains(s, "historical data")
}

type busyLimiter struct {
	mu    sync.Mutex
	until time.Time
}

func (l *busyLimiter) wait() {
	for {
		l.mu.Lock()
		d := time.Until(l.until)
		l.mu.Unlock()
		if d <= 0 {
			return
		}
		time.Sleep(d)
	}
}

func (l *busyLimiter) delay(d time.Duration) {
	l.mu.Lock()
	until := time.Now().Add(d)
	if until.After(l.until) {
		l.until = until
	}
	l.mu.Unlock()
}
