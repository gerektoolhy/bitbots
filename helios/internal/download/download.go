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

const (
	defaultWorkers = 1
	dayChartPath   = "/api/chart/station/day/v2"
	monthChartPath = "/api/chart/station/month"
	yearChartPath  = "/api/chart/station/year"
)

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
	if !isPlantChartCurl(req.URL) {
		return nil, fmt.Errorf("this version expects a plant day, month, or year chart curl, got %s", req.URL)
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
	if err := MigrateMinuteFiles(plantDir); err != nil {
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
		path := MinuteFile(plantDir, day)
		refreshToday := day == today
		// Keep complete days that already contain chart points. Retry empty
		// files: SolisCloud sometimes returns a successful empty payload.
		if !refreshToday && CompleteDayFile(path) && fileHasSeries(path) {
			result.Skipped++
			fmt.Printf("skip  minute %s\n", day)
			continue
		}
		pending = append(pending, day)
	}

	limiter := &busyLimiter{}
	if err := downloadDays(client, body, plantDir, pending, opt, result, limiter); err != nil {
		sort.Strings(result.Failed)
		return result, err
	}
	if err := downloadPeriods(client, body, monthsBetween(start, end), today[:7], opt, result, limiter, periodJob{
		label:   "day",
		path:    client.URL(monthChartPath),
		file:    func(period string) string { return MonthChartFile(plantDir, period) },
		fetch:   client.StationMonth,
		refresh: true,
	}); err != nil {
		sort.Strings(result.Failed)
		return result, err
	}
	if err := downloadPeriods(client, body, yearsBetween(start, end), today[:4], opt, result, limiter, periodJob{
		label:   "month",
		path:    client.URL(yearChartPath),
		file:    func(period string) string { return YearChartFile(plantDir, period) },
		fetch:   client.StationYear,
		refresh: true,
	}); err != nil {
		sort.Strings(result.Failed)
		return result, err
	}
	sort.Strings(result.Failed)
	return result, nil
}

func isPlantChartCurl(rawURL string) bool {
	return strings.Contains(rawURL, "/chart/station/day") ||
		strings.Contains(rawURL, "/chart/station/month") ||
		strings.Contains(rawURL, "/chart/station/year")
}

func downloadDays(client *solis.Client, body map[string]any, plantDir string, days []string, opt Options, result *Result, limiter *busyLimiter) error {
	if len(days) == 0 {
		return nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	jobs := make(chan string)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var firstErr error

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
				if err := downloadOneDay(client, body, plantDir, day, opt, result, &mu, limiter); err != nil {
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

func downloadOneDay(client *solis.Client, body map[string]any, plantDir, day string, opt Options, result *Result, mu *sync.Mutex, limiter *busyLimiter) error {
	path := MinuteFile(plantDir, day)
	env, err := fetchChart(func() (*solis.Envelope, error) {
		return client.StationDay(client.URL(dayChartPath), body, day)
	}, "minute "+day, opt, mu, limiter)
	if err != nil {
		mu.Lock()
		result.Failed = append(result.Failed, day)
		fmt.Printf("fail  minute %s: %v\n", day, err)
		mu.Unlock()
		return err
	}
	if err := WriteJSON(path, env.Raw); err != nil {
		return writeError{err}
	}
	mu.Lock()
	result.Saved++
	if env.HasDaySeries() {
		fmt.Printf("saved minute %s\n", day)
	} else {
		fmt.Printf("empty minute %s\n", day)
	}
	mu.Unlock()
	return nil
}

type periodJob struct {
	label   string
	path    string
	file    func(period string) string
	fetch   func(chartURL string, template map[string]any, period string) (*solis.Envelope, error)
	refresh bool
}

func downloadPeriods(client *solis.Client, body map[string]any, periods []string, current string, opt Options, result *Result, limiter *busyLimiter, job periodJob) error {
	var mu sync.Mutex
	for _, period := range periods {
		path := job.file(period)
		refresh := job.refresh && period == current
		if !refresh && CompleteDayFile(path) && fileHasChartRows(path) {
			result.Skipped++
			fmt.Printf("skip  %s %s\n", job.label, period)
			continue
		}
		env, err := fetchChart(func() (*solis.Envelope, error) {
			return job.fetch(job.path, body, period)
		}, job.label+" "+period, opt, &mu, limiter)
		if err != nil {
			result.Failed = append(result.Failed, job.label+" "+period)
			fmt.Printf("fail  %s %s: %v\n", job.label, period, err)
			if isAuthError(err) {
				return err
			}
			continue
		}
		if err := WriteJSON(path, env.Raw); err != nil {
			return err
		}
		result.Saved++
		if env.HasChartRows() {
			fmt.Printf("saved %s %s\n", job.label, period)
		} else {
			fmt.Printf("empty %s %s\n", job.label, period)
		}
		if opt.Pause > 0 {
			time.Sleep(opt.Pause)
		}
	}
	return nil
}

func fetchChart(call func() (*solis.Envelope, error), label string, opt Options, mu *sync.Mutex, limiter *busyLimiter) (*solis.Envelope, error) {
	var lastErr error
	var env *solis.Envelope
	normalAttempt := 0
	busyAttempt := 0
	for {
		limiter.wait()
		env, lastErr = call()
		if lastErr == nil {
			lastErr = env.Err()
		}
		if lastErr == nil {
			return env, nil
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
			fmt.Printf("wait  %s: SolisCloud is loading historical data, retrying in %s (%d/%d)\n", label, wait, busyAttempt, opt.MaxBusyRetries)
			mu.Unlock()
			continue
		}
		normalAttempt++
		if normalAttempt >= opt.MaxRetries {
			break
		}
		mu.Lock()
		fmt.Printf("retry %s (%d/%d): %v\n", label, normalAttempt, opt.MaxRetries, lastErr)
		mu.Unlock()
		time.Sleep(time.Duration(normalAttempt) * time.Second)
	}
	return nil, lastErr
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

func monthsBetween(start, end string) []string {
	startMonth, err1 := time.Parse("2006-01", start[:7])
	endMonth, err2 := time.Parse("2006-01", end[:7])
	if err1 != nil || err2 != nil {
		return nil
	}
	var months []string
	for month := endMonth; !month.Before(startMonth); month = month.AddDate(0, -1, 0) {
		months = append(months, month.Format("2006-01"))
	}
	return months
}

func yearsBetween(start, end string) []string {
	startYear := start[:4]
	endYear := end[:4]
	var years []string
	for year := endYear; year >= startYear; year = previousYear(year) {
		years = append(years, year)
	}
	return years
}

func previousYear(year string) string {
	t, err := time.Parse("2006", year)
	if err != nil {
		return year
	}
	return t.AddDate(-1, 0, 0).Format("2006")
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
	env, ok := readEnvelope(path)
	return ok && env.HasDaySeries()
}

func fileHasChartRows(path string) bool {
	env, ok := readEnvelope(path)
	return ok && env.HasChartRows()
}

func readEnvelope(path string) (*solis.Envelope, bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	var env solis.Envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, false
	}
	env.Raw = raw
	if len(env.Data) == 0 {
		var wrap struct {
			Data json.RawMessage `json:"data"`
		}
		_ = json.Unmarshal(raw, &wrap)
		env.Data = wrap.Data
	}
	return &env, true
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
