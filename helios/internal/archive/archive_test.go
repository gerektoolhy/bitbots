package archive

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDayConvertsWattsAndIntegratesEnergy(t *testing.T) {
	root := t.TempDir()
	plant := filepath.Join(root, "Test Plant")
	if err := os.MkdirAll(plant, 0o755); err != nil {
		t.Fatal(err)
	}
	raw := `{
	  "success": true,
	  "code": "0",
	  "data": {
	    "time": [0, 300000, 600000],
	    "timeStr": ["00:00:00", "00:05:00", "00:10:00"],
	    "power": [0, 6000, 0],
	    "familyLoadPowerList": [1000, 1000, 1000],
	    "psum": [-1000, 2000, -500],
	    "batteryPower": [0, 0, 0],
	    "batteryCapacitySocList": [0, 0, 0]
	  }
	}`
	if err := os.WriteFile(filepath.Join(plant, "station_data.2026-07-07.json"), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}

	store := Store{Root: root}
	day, err := store.Day("Test Plant", "2026-07-07")
	if err != nil {
		t.Fatal(err)
	}
	if !day.HasSeries || len(day.Points) != 3 {
		t.Fatalf("points = %+v", day.Points)
	}
	if day.Points[1].PV != 6 {
		t.Fatalf("pv kW = %v", day.Points[1].PV)
	}
	if day.Summary.YieldKWh != 0.5 {
		t.Fatalf("yield = %v", day.Summary.YieldKWh)
	}
	if day.Summary.ConsumeKWh != 0.25 {
		t.Fatalf("consume = %v", day.Summary.ConsumeKWh)
	}
}

func TestDayReadsMinuteFolderAndOfficialTotals(t *testing.T) {
	root := t.TempDir()
	plant := filepath.Join(root, "Test Plant")
	if err := os.MkdirAll(filepath.Join(plant, "minute"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(plant, "day"), 0o755); err != nil {
		t.Fatal(err)
	}
	minute := `{
	  "success": true,
	  "code": "0",
	  "data": {
	    "time": [0, 300000, 600000],
	    "timeStr": ["00:00:00", "00:05:00", "00:10:00"],
	    "power": [0, 6000, 0],
	    "familyLoadPowerList": [1000, 1000, 1000],
	    "psum": [-1000, 2000, -500]
	  }
	}`
	if err := os.WriteFile(filepath.Join(plant, "minute", "station_data.2026-09-01.json"), []byte(minute), 0o644); err != nil {
		t.Fatal(err)
	}
	month := `{
	  "success": true,
	  "code": "0",
	  "data": [
	    {"dateStr":"2026-09-01","energy":22,"consumeEnergy":19.56,"gridPurchasedEnergy":11.18,"gridSellEnergy":13.62}
	  ]
	}`
	if err := os.WriteFile(filepath.Join(plant, "day", "station_month.2026-09.json"), []byte(month), 0o644); err != nil {
		t.Fatal(err)
	}

	store := Store{Root: root}
	days, err := store.Days("Test Plant")
	if err != nil {
		t.Fatal(err)
	}
	if len(days) != 1 || days[0] != "2026-09-01" {
		t.Fatalf("days = %v", days)
	}
	day, err := store.Day("Test Plant", "2026-09-01")
	if err != nil {
		t.Fatal(err)
	}
	if day.Summary.YieldKWh != 22 || day.Summary.ConsumeKWh != 19.56 || day.Summary.ImportKWh != 11.18 || day.Summary.ExportKWh != 13.62 {
		t.Fatalf("summary = %+v", day.Summary)
	}
}

func TestRangeViewsReadDayMonthAndYearTotals(t *testing.T) {
	root := t.TempDir()
	plant := filepath.Join(root, "Test Plant")
	if err := os.MkdirAll(filepath.Join(plant, "day"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(plant, "month"), 0o755); err != nil {
		t.Fatal(err)
	}
	month := `{
	  "success": true,
	  "code": "0",
	  "data": [
	    {"dateStr":"2026-09-01","energy":22,"consumeEnergy":19.56,"gridPurchasedEnergy":11.18,"gridSellEnergy":13.62},
	    {"dateStr":"2026-09-02","energy":10,"consumeEnergy":8,"gridPurchasedEnergy":4,"gridSellEnergy":6}
	  ]
	}`
	year := `{
	  "success": true,
	  "code": "0",
	  "data": [
	    {"dateStr":"2026-08","energy":100,"consumeEnergy":80,"gridPurchasedEnergy":40,"gridSellEnergy":60},
	    {"dateStr":"2026-09","energy":32,"consumeEnergy":27.56,"gridPurchasedEnergy":15.18,"gridSellEnergy":19.62}
	  ]
	}`
	if err := os.WriteFile(filepath.Join(plant, "day", "station_month.2026-09.json"), []byte(month), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(plant, "month", "station_year.2026.json"), []byte(year), 0o644); err != nil {
		t.Fatal(err)
	}

	store := Store{Root: root}
	dayView, err := store.MonthDays("Test Plant", "2026-09")
	if err != nil {
		t.Fatal(err)
	}
	if len(dayView.Points) != 2 || dayView.Summary.YieldKWh != 32 {
		t.Fatalf("day view = %+v", dayView)
	}
	monthView, err := store.YearMonths("Test Plant", "2026")
	if err != nil {
		t.Fatal(err)
	}
	if len(monthView.Points) != 2 || monthView.Points[1].YieldKWh != 32 {
		t.Fatalf("month view = %+v", monthView)
	}
	lifetime, err := store.Lifetime("Test Plant")
	if err != nil {
		t.Fatal(err)
	}
	if len(lifetime.Points) != 1 || lifetime.Summary.YieldKWh != 132 {
		t.Fatalf("lifetime = %+v", lifetime)
	}
}

func TestRejectsPathTraversal(t *testing.T) {
	store := Store{Root: t.TempDir()}
	if _, err := store.Day("../secret", "2026-07-07"); err == nil {
		t.Fatal("expected invalid plant id")
	}
}
