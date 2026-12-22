package download

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSanitizePlantName(t *testing.T) {
	got := sanitizeName(`trinti Šatrininkų g.30, Vilnius`)
	if got != `trinti Šatrininkų g.30, Vilnius` {
		t.Fatalf("got %q", got)
	}
	if sanitizeName(`a/b:c`) != "a_b_c" {
		t.Fatalf("slash not replaced")
	}
}

func TestCompleteDayFile(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "station_data.2026-12-22.json")
	if err := os.WriteFile(good, []byte(`{"success":true,"code":"0","msg":"success","data":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if !CompleteDayFile(good) {
		t.Fatal("expected complete file")
	}

	partial := filepath.Join(dir, "station_data.2026-12-21.json")
	if err := os.WriteFile(partial, []byte(`{"success":true`), 0o644); err != nil {
		t.Fatal(err)
	}
	if CompleteDayFile(partial) {
		t.Fatal("truncated json should be incomplete")
	}
}

func TestMigrateMinuteFiles(t *testing.T) {
	dir := t.TempDir()
	legacy := filepath.Join(dir, "station_data.2026-12-21.json")
	if err := os.WriteFile(legacy, []byte(`{"success":true,"code":"0","data":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := MigrateMinuteFiles(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Fatal("legacy file should move")
	}
	if _, err := os.Stat(filepath.Join(dir, "minute", "station_data.2026-12-21.json")); err != nil {
		t.Fatal(err)
	}
}
