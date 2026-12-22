package download

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"helios/internal/curlcmd"
)

func TestParallelDownloadWritesEachDay(t *testing.T) {
	var inFlight atomic.Int32
	var maxInFlight atomic.Int32

	mux := http.NewServeMux()
	mux.HandleFunc("/api/station/detail", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{
			"success": true,
			"code":    "0",
			"msg":     "success",
			"data": map[string]any{
				"stationName":        "Test Plant",
				"timeZone":           2,
				"money":              "EUR",
				"fisGenerateTimeStr": "20/12/2026",
			},
		})
	})
	mux.HandleFunc("/api/chart/station/day/v2", func(w http.ResponseWriter, r *http.Request) {
		n := inFlight.Add(1)
		for {
			cur := maxInFlight.Load()
			if n <= cur || maxInFlight.CompareAndSwap(cur, n) {
				break
			}
		}
		time.Sleep(40 * time.Millisecond)
		defer inFlight.Add(-1)

		body, _ := io.ReadAll(r.Body)
		var payload map[string]any
		_ = json.Unmarshal(body, &payload)
		day, _ := payload["time"].(string)
		writeJSON(w, map[string]any{
			"success": true,
			"code":    "0",
			"msg":     "success",
			"data": map[string]any{
				"time":  []int64{1},
				"power": []float64{10},
				"day":   day,
			},
		})
	})
	handlePeriodCharts(mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	req, err := curlcmd.Parse(fmt.Sprintf(`curl --url '%s/api/chart/station/day/v2' \
  -b 'token=token_example' \
  --data-raw '{"id":"plant-1","money":"EUR","timeZone":2,"time":"2026-12-22","version":1,"localTime":1,"localTimeZone":2,"language":"2"}'`, srv.URL))
	if err != nil {
		t.Fatal(err)
	}

	out := t.TempDir()
	result, err := Run(req, Options{
		OutDir:   out,
		StartDay: "2026-12-20",
		EndDay:   "2026-12-22",
		Workers:  4,
		Pause:    time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Saved != 5 {
		t.Fatalf("saved = %d", result.Saved)
	}
	if maxInFlight.Load() < 2 {
		t.Fatalf("expected overlapping downloads, max in flight = %d", maxInFlight.Load())
	}
	for _, day := range []string{"2026-12-20", "2026-12-21", "2026-12-22"} {
		path := filepath.Join(out, "Test Plant", "minute", "station_data."+day+".json")
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("missing %s: %v", path, err)
		}
	}
	if _, err := os.Stat(filepath.Join(out, "Test Plant", "day", "station_month.2026-12.json")); err != nil {
		t.Fatalf("missing day totals: %v", err)
	}
	if _, err := os.Stat(filepath.Join(out, "Test Plant", "month", "station_year.2026.json")); err != nil {
		t.Fatalf("missing month totals: %v", err)
	}
}

func TestBusyHistoricalResponseIsRetried(t *testing.T) {
	var chartCalls atomic.Int32

	mux := http.NewServeMux()
	mux.HandleFunc("/api/station/detail", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{
			"success": true,
			"code":    "0",
			"msg":     "success",
			"data": map[string]any{
				"stationName":        "Test Plant",
				"timeZone":           2,
				"money":              "EUR",
				"fisGenerateTimeStr": "22/12/2026",
			},
		})
	})
	mux.HandleFunc("/api/chart/station/day/v2", func(w http.ResponseWriter, r *http.Request) {
		n := chartCalls.Add(1)
		// The first chart call is the session check. Busy replies start after that.
		if n == 2 || n == 3 {
			writeJSON(w, map[string]any{
				"success": false,
				"code":    "B0751",
				"msg":     "We are querying your historical data. Loading may take some time. Please wait.",
				"data":    nil,
			})
			return
		}
		writeJSON(w, map[string]any{
			"success": true,
			"code":    "0",
			"msg":     "success",
			"data": map[string]any{
				"time":  []int64{1},
				"power": []float64{10},
			},
		})
	})
	handlePeriodCharts(mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	req, err := curlcmd.Parse(fmt.Sprintf(`curl --url '%s/api/chart/station/day/v2' \
  -b 'token=token_example' \
  --data-raw '{"id":"plant-1","money":"EUR","timeZone":2,"time":"2026-12-22","version":1,"localTime":1,"localTimeZone":2,"language":"2"}'`, srv.URL))
	if err != nil {
		t.Fatal(err)
	}

	out := t.TempDir()
	result, err := Run(req, Options{
		OutDir:         out,
		StartDay:       "2026-12-22",
		EndDay:         "2026-12-22",
		Workers:        1,
		Pause:          time.Millisecond,
		BusyWait:       5 * time.Millisecond,
		MaxBusyRetries: 5,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Saved != 3 || len(result.Failed) != 0 {
		t.Fatalf("saved=%d failed=%v", result.Saved, result.Failed)
	}
	if chartCalls.Load() < 4 {
		t.Fatalf("expected busy retries, chart calls = %d", chartCalls.Load())
	}
}

func TestSuccessfulEmptyPastMinuteIsSkipped(t *testing.T) {
	var dayCalls atomic.Int32

	mux := http.NewServeMux()
	mux.HandleFunc("/api/station/detail", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{
			"success": true,
			"code":    "0",
			"msg":     "success",
			"data": map[string]any{
				"stationName":        "Test Plant",
				"timeZone":           2,
				"money":              "EUR",
				"fisGenerateTimeStr": "20/11/2026",
			},
		})
	})
	mux.HandleFunc("/api/chart/station/day/v2", func(w http.ResponseWriter, r *http.Request) {
		dayCalls.Add(1)
		writeJSON(w, map[string]any{
			"success": true,
			"code":    "0",
			"msg":     "success",
			"data": map[string]any{
				"time":  []int64{1},
				"power": []float64{10},
			},
		})
	})
	handlePeriodCharts(mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	req, err := curlcmd.Parse(fmt.Sprintf(`curl --url '%s/api/chart/station/day/v2' \
  -b 'token=token_example' \
  --data-raw '{"id":"plant-1","money":"EUR","timeZone":2,"time":"2026-12-22","version":1,"localTime":1,"localTimeZone":2,"language":"2"}'`, srv.URL))
	if err != nil {
		t.Fatal(err)
	}

	out := t.TempDir()
	plant := filepath.Join(out, "Test Plant", "minute")
	if err := os.MkdirAll(plant, 0o755); err != nil {
		t.Fatal(err)
	}
	empty := filepath.Join(plant, "station_data.2026-11-15.json")
	if err := os.WriteFile(empty, []byte(`{"success":true,"code":"0","msg":"success","data":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	result, err := Run(req, Options{
		OutDir:   out,
		StartDay: "2026-11-15",
		EndDay:   "2026-11-15",
		Workers:  1,
		Pause:    time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Skipped < 1 {
		t.Fatalf("skipped = %d", result.Skipped)
	}
	if dayCalls.Load() != 1 {
		t.Fatalf("past empty minute should not be requested again, day calls = %d", dayCalls.Load())
	}
}

func TestMonthCurlDownloadsMinuteDayAndMonthFolders(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/station/detail", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{
			"success": true,
			"code":    "0",
			"msg":     "success",
			"data": map[string]any{
				"stationName":        "Test Plant",
				"timeZone":           2,
				"money":              "EUR",
				"fisGenerateTimeStr": "22/12/2026",
			},
		})
	})
	mux.HandleFunc("/api/chart/station/day/v2", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{
			"success": true,
			"code":    "0",
			"msg":     "success",
			"data": map[string]any{
				"time":  []int64{1},
				"power": []float64{10},
			},
		})
	})
	handlePeriodCharts(mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	req, err := curlcmd.Parse(fmt.Sprintf(`curl --url '%s/api/chart/station/month' \
  -b 'token=token_example' \
  --data-raw '{"id":"plant-1","money":"EUR","timeZone":2,"month":"2026-12","version":1,"localTime":1,"localTimeZone":2,"language":"2"}'`, srv.URL))
	if err != nil {
		t.Fatal(err)
	}

	out := t.TempDir()
	plant := filepath.Join(out, "Test Plant")
	if err := os.MkdirAll(plant, 0o755); err != nil {
		t.Fatal(err)
	}
	legacy := filepath.Join(plant, "station_data.2026-12-21.json")
	if err := os.WriteFile(legacy, []byte(`{"success":true,"code":"0","msg":"success","data":{"time":[1],"power":[4]}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	result, err := Run(req, Options{
		OutDir:   out,
		StartDay: "2026-12-21",
		EndDay:   "2026-12-22",
		Workers:  1,
		Pause:    time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Failed) != 0 {
		t.Fatalf("failed = %v", result.Failed)
	}
	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Fatal("legacy minute file should move into minute/")
	}
	if _, err := os.Stat(filepath.Join(plant, "minute", "station_data.2026-12-21.json")); err != nil {
		t.Fatalf("migrated minute file missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(plant, "minute", "station_data.2026-12-22.json")); err != nil {
		t.Fatalf("downloaded minute file missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(plant, "day", "station_month.2026-12.json")); err != nil {
		t.Fatalf("day totals missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(plant, "month", "station_year.2026.json")); err != nil {
		t.Fatalf("month totals missing: %v", err)
	}
}

func handlePeriodCharts(mux *http.ServeMux) {
	mux.HandleFunc("/api/chart/station/month", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var payload map[string]any
		_ = json.Unmarshal(body, &payload)
		month, _ := payload["month"].(string)
		writeJSON(w, map[string]any{
			"success": true,
			"code":    "0",
			"msg":     "success",
			"data": []map[string]any{
				{"dateStr": month + "-01", "energy": 22.0, "consumeEnergy": 19.56, "gridPurchasedEnergy": 11.18, "gridSellEnergy": 13.62},
			},
		})
	})
	mux.HandleFunc("/api/chart/station/year", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var payload map[string]any
		_ = json.Unmarshal(body, &payload)
		year, _ := payload["year"].(string)
		writeJSON(w, map[string]any{
			"success": true,
			"code":    "0",
			"msg":     "success",
			"data": []map[string]any{
				{"dateStr": year + "-01", "energy": 24.9},
			},
		})
	})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
