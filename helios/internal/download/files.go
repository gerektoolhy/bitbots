package download

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"helios/internal/solis"
)

func PlantDir(root, plantName string) string {
	return filepath.Join(root, sanitizeName(plantName))
}

func DayFile(plantDir, day string) string {
	return filepath.Join(plantDir, fmt.Sprintf("station_data.%s.json", day))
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
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".partial") {
			_ = os.Remove(filepath.Join(dir, entry.Name()))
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
