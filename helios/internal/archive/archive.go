package archive

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

var dayFile = regexp.MustCompile(`^station_data\.(\d{4}-\d{2}-\d{2})\.json$`)

type Store struct {
	Root string
}

type Plant struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	StationID    string  `json:"stationId"`
	Sno          string  `json:"sno"`
	Capacity     float64 `json:"capacity"`
	CapacityUnit string  `json:"capacityUnit"`
	TimeZone     int     `json:"timeZone"`
	TimeZoneStr  string  `json:"timeZoneStr"`
	Address      string  `json:"address"`
	City         string  `json:"city"`
	Country      string  `json:"country"`
	FirstDay     string  `json:"firstDay"`
	LastDay      string  `json:"lastDay"`
	DayCount     int     `json:"dayCount"`
}

type DaySummary struct {
	Date       string  `json:"date"`
	HasSeries  bool    `json:"hasSeries"`
	YieldKWh   float64 `json:"yieldKWh"`
	ConsumeKWh float64 `json:"consumeKWh"`
	ImportKWh  float64 `json:"importKWh"`
	ExportKWh  float64 `json:"exportKWh"`
}

type Point struct {
	Time    string  `json:"time"`
	PV      float64 `json:"pv"`
	Load    float64 `json:"load"`
	Grid    float64 `json:"grid"`
	Battery float64 `json:"battery"`
	SOC     float64 `json:"soc"`
}

type Day struct {
	Date      string     `json:"date"`
	HasSeries bool       `json:"hasSeries"`
	Summary   DaySummary `json:"summary"`
	Points    []Point    `json:"points"`
}

type envelope struct {
	Success bool            `json:"success"`
	Code    string          `json:"code"`
	Data    json.RawMessage `json:"data"`
}

func (s Store) Plants() ([]Plant, error) {
	entries, err := os.ReadDir(s.Root)
	if err != nil {
		return nil, err
	}
	var plants []Plant
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		plant, err := s.Plant(entry.Name())
		if err != nil {
			continue
		}
		plants = append(plants, plant)
	}
	sort.Slice(plants, func(i, j int) bool { return plants[i].Name < plants[j].Name })
	return plants, nil
}

func (s Store) Plant(id string) (Plant, error) {
	dir, err := s.plantDir(id)
	if err != nil {
		return Plant{}, err
	}
	days, err := s.Days(id)
	if err != nil {
		return Plant{}, err
	}
	plant := Plant{
		ID:           id,
		Name:         id,
		CapacityUnit: "kWp",
	}
	if raw, err := os.ReadFile(filepath.Join(dir, "plant.json")); err == nil {
		var env envelope
		if json.Unmarshal(raw, &env) == nil {
			var data map[string]any
			if json.Unmarshal(env.Data, &data) == nil {
				if name := asString(data["stationName"]); name != "" {
					plant.Name = name
				}
				plant.StationID = asString(data["id"])
				plant.Sno = asString(data["sno"])
				plant.Capacity = asFloat(data["capacity"])
				if unit := asString(data["capacityStr"]); unit != "" {
					plant.CapacityUnit = unit
				}
				plant.TimeZone = int(asFloat(data["timeZone"]))
				plant.TimeZoneStr = asString(data["timeZoneStr"])
				plant.Address = asString(data["addr"])
				plant.City = asString(data["cityStr"])
				plant.Country = asString(data["countryStr"])
			}
		}
	}
	plant.DayCount = len(days)
	if len(days) > 0 {
		plant.FirstDay = days[0]
		plant.LastDay = days[len(days)-1]
	}
	return plant, nil
}

func (s Store) Days(id string) ([]string, error) {
	dir, err := s.plantDir(id)
	if err != nil {
		return nil, err
	}
	seen := map[string]struct{}{}
	for _, folder := range []string{filepath.Join(dir, "minute"), dir} {
		entries, err := os.ReadDir(folder)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		for _, entry := range entries {
			match := dayFile.FindStringSubmatch(entry.Name())
			if match == nil {
				continue
			}
			seen[match[1]] = struct{}{}
		}
	}
	days := make([]string, 0, len(seen))
	for day := range seen {
		days = append(days, day)
	}
	sort.Strings(days)
	return days, nil
}

func (s Store) Day(id, date string) (Day, error) {
	if _, err := time.Parse("2006-01-02", date); err != nil {
		return Day{}, fmt.Errorf("invalid date")
	}
	dir, err := s.plantDir(id)
	if err != nil {
		return Day{}, err
	}
	raw, err := readMinuteFile(dir, date)
	if err != nil {
		return Day{}, err
	}
	var env envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return Day{}, err
	}
	var data map[string]any
	if len(env.Data) > 0 && string(env.Data) != "null" {
		_ = json.Unmarshal(env.Data, &data)
	}
	day := Day{Date: date, Points: []Point{}}
	times := asStringSlice(data["timeStr"])
	pv := asFloatSlice(data["power"])
	load := asFloatSlice(data["familyLoadPowerList"])
	grid := asFloatSlice(data["psum"])
	battery := asFloatSlice(data["batteryPower"])
	soc := asFloatSlice(data["batteryCapacitySocList"])
	stamps := asFloatSlice(data["time"])
	n := len(times)
	if n == 0 {
		n = len(pv)
	}
	for i := 0; i < n; i++ {
		point := Point{
			Time:    atString(times, i),
			PV:      atFloat(pv, i) / 1000,
			Load:    atFloat(load, i) / 1000,
			Grid:    atFloat(grid, i) / 1000,
			Battery: atFloat(battery, i) / 1000,
			SOC:     atFloat(soc, i),
		}
		if point.Time == "" && i < len(stamps) {
			point.Time = time.UnixMilli(int64(stamps[i])).Format("15:04:05")
		}
		day.Points = append(day.Points, point)
	}
	day.HasSeries = len(day.Points) > 0
	day.Summary = summarize(date, stamps, pv, load, grid, day.HasSeries)
	if official, ok := officialDaySummary(dir, date); ok {
		day.Summary.YieldKWh = official.YieldKWh
		day.Summary.ConsumeKWh = official.ConsumeKWh
		day.Summary.ImportKWh = official.ImportKWh
		day.Summary.ExportKWh = official.ExportKWh
	}
	return day, nil
}

func readMinuteFile(dir, date string) ([]byte, error) {
	for _, path := range []string{
		filepath.Join(dir, "minute", "station_data."+date+".json"),
		filepath.Join(dir, "station_data."+date+".json"),
	} {
		raw, err := os.ReadFile(path)
		if err == nil {
			return raw, nil
		}
		if !os.IsNotExist(err) {
			return nil, err
		}
	}
	return nil, os.ErrNotExist
}

func officialDaySummary(dir, date string) (DaySummary, bool) {
	raw, err := os.ReadFile(filepath.Join(dir, "day", "station_month."+date[:7]+".json"))
	if err != nil {
		return DaySummary{}, false
	}
	var env envelope
	if json.Unmarshal(raw, &env) != nil || len(env.Data) == 0 {
		return DaySummary{}, false
	}
	var rows []map[string]any
	if json.Unmarshal(env.Data, &rows) != nil {
		return DaySummary{}, false
	}
	for _, row := range rows {
		if asString(row["dateStr"]) != date {
			continue
		}
		consume := asFloat(row["consumeEnergy"])
		if consume == 0 {
			consume = asFloat(row["homeLoadEnergy"])
		}
		return DaySummary{
			Date:       date,
			YieldKWh:   round2(asFloat(row["energy"])),
			ConsumeKWh: round2(consume),
			ImportKWh:  round2(asFloat(row["gridPurchasedEnergy"])),
			ExportKWh:  round2(asFloat(row["gridSellEnergy"])),
		}, true
	}
	return DaySummary{}, false
}

func summarize(date string, stamps, pv, load, grid []float64, hasSeries bool) DaySummary {
	summary := DaySummary{Date: date, HasSeries: hasSeries}
	summary.YieldKWh = energyKWh(stamps, pv, nil)
	summary.ConsumeKWh = energyKWh(stamps, load, nil)
	summary.ImportKWh = energyKWh(stamps, grid, func(v float64) bool { return v < 0 })
	summary.ExportKWh = energyKWh(stamps, grid, func(v float64) bool { return v > 0 })
	return summary
}

func energyKWh(stamps, values []float64, keep func(float64) bool) float64 {
	if len(values) == 0 {
		return 0
	}
	var wattHours float64
	for i, value := range values {
		if keep != nil && !keep(value) {
			continue
		}
		hours := 5.0 / 60.0
		if i+1 < len(stamps) && stamps[i+1] > stamps[i] {
			hours = (stamps[i+1] - stamps[i]) / 1000 / 3600
		} else if i > 0 && i < len(stamps) && stamps[i] > stamps[i-1] {
			hours = (stamps[i] - stamps[i-1]) / 1000 / 3600
		}
		wattHours += abs(value) * hours
	}
	return round2(wattHours / 1000)
}

func (s Store) plantDir(id string) (string, error) {
	if id == "" || strings.Contains(id, "..") || strings.ContainsAny(id, `/\`) {
		return "", fmt.Errorf("invalid plant id")
	}
	dir := filepath.Join(s.Root, id)
	info, err := os.Stat(dir)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("plant not found")
	}
	return dir, nil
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
	default:
		return ""
	}
}

func asFloat(v any) float64 {
	switch t := v.(type) {
	case float64:
		return t
	case json.Number:
		n, _ := t.Float64()
		return n
	default:
		return 0
	}
}

func asFloatSlice(v any) []float64 {
	list, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]float64, len(list))
	for i, item := range list {
		out[i] = asFloat(item)
	}
	return out
}

func asStringSlice(v any) []string {
	list, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]string, len(list))
	for i, item := range list {
		out[i] = asString(item)
	}
	return out
}

func atFloat(values []float64, i int) float64 {
	if i < 0 || i >= len(values) {
		return 0
	}
	return values[i]
}

func atString(values []string, i int) string {
	if i < 0 || i >= len(values) {
		return ""
	}
	return values[i]
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

func round2(v float64) float64 {
	return float64(int(v*100+0.5)) / 100
}
