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

func TestRejectsPathTraversal(t *testing.T) {
	store := Store{Root: t.TempDir()}
	if _, err := store.Day("../secret", "2026-07-07"); err == nil {
		t.Fatal("expected invalid plant id")
	}
}
