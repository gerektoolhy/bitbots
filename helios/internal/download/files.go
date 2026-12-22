package download

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"helios/internal/solis"
)

var (
	legacyMinuteFile = regexp.MustCompile(`^station_data\.(\d{4}-\d{2}-\d{2})\.json$`)
)

func PlantDir(root, plantName string) string {
	return filepath.Join(root, sanitizeName(plantName))
}

func MinuteDir(plantDir string) string {
	return filepath.Join(plantDir, "minute")
}

func DayDir(plantDir string) string {
	return filepath.Join(plantDir, "day")
}

func MonthDir(plantDir string) string {
	return filepath.Join(plantDir, "month")
}

func DayFile(plantDir, day string) string {
	return MinuteFile(plantDir, day)
}

func MinuteFile(plantDir, day string) string {
	return filepath.Join(MinuteDir(plantDir), fmt.Sprintf("station_data.%s.json", day))
}

func MonthChartFile(plantDir, month string) string {
	return filepath.Join(DayDir(plantDir), fmt.Sprintf("station_month.%s.json", month))
}

func YearChartFile(plantDir, year string) string {
	return filepath.Join(MonthDir(plantDir), fmt.Sprintf("station_year.%s.json", year))
}

func WriteJSON(path string, raw []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	pretty, err := prettyJSON(raw)
	if err != nil {
		pretty = raw
	}
	partial := path + ".partial"
	if err := os.WriteFile(partial, pretty, 0o644); err != nil {
		return err
	}
	return os.Rename(partial, path)
}

func CompleteDayFile(path string) bool {
	raw, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	var env solis.Envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return false
	}
	return env.Err() == nil
}

func RemovePartials(dir string) error {
	return filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if entry.IsDir() {
			return nil
		}
		if strings.HasSuffix(entry.Name(), ".partial") {
			_ = os.Remove(path)
		}
		return nil
	})
}

func MigrateMinuteFiles(plantDir string) error {
	entries, err := os.ReadDir(plantDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	minuteDir := MinuteDir(plantDir)
	for _, entry := range entries {
		if entry.IsDir() || !legacyMinuteFile.MatchString(entry.Name()) {
			continue
		}
		if err := os.MkdirAll(minuteDir, 0o755); err != nil {
			return err
		}
		src := filepath.Join(plantDir, entry.Name())
		dst := filepath.Join(minuteDir, entry.Name())
		if _, err := os.Stat(dst); err == nil {
			if CompleteDayFile(dst) {
				_ = os.Remove(src)
			}
			continue
		} else if !os.IsNotExist(err) {
			return err
		}
		if err := os.Rename(src, dst); err != nil {
			return err
		}
	}
	return nil
}

func sanitizeName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "plant"
	}
	var b strings.Builder
	for _, r := range name {
		switch r {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|':
			b.WriteByte('_')
		default:
			if unicode.IsControl(r) {
				b.WriteByte('_')
				continue
			}
			b.WriteRune(r)
		}
	}
	out := strings.TrimSpace(b.String())
	if out == "" {
		return "plant"
	}
	return out
}

func prettyJSON(raw []byte) ([]byte, error) {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, err
	}
	out, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}
