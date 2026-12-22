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
	if result.Saved != 3 {
		t.Fatalf("saved = %d", result.Saved)
	}
	if maxInFlight.Load() < 2 {
		t.Fatalf("expected overlapping downloads, max in flight = %d", maxInFlight.Load())
	}
	for _, day := range []string{"2026-12-20", "2026-12-21", "2026-12-22"} {
		path := filepath.Join(out, "Test Plant", "station_data."+day+".json")
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("missing %s: %v", path, err)
		}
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
	if result.Saved != 1 || len(result.Failed) != 0 {
		t.Fatalf("saved=%d failed=%v", result.Saved, result.Failed)
	}
	if chartCalls.Load() < 4 {
		t.Fatalf("expected busy retries, chart calls = %d", chartCalls.Load())
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
