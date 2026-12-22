package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"

	"helios/internal/archive"
)

func main() {
	dataDir := flag.String("data", "data", "folder with downloaded plant history")
	addr := flag.String("addr", "127.0.0.1:8787", "local listen address")
	webDir := flag.String("web", "web/dist", "built React app directory")
	flag.Parse()

	store := archive.Store{Root: *dataDir}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /api/plants", func(w http.ResponseWriter, r *http.Request) {
		plants, err := store.Plants()
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, plants)
	})
	mux.HandleFunc("GET /api/plants/{id}", func(w http.ResponseWriter, r *http.Request) {
		plant, err := store.Plant(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusNotFound, err)
			return
		}
		writeJSON(w, http.StatusOK, plant)
	})
	mux.HandleFunc("GET /api/plants/{id}/days", func(w http.ResponseWriter, r *http.Request) {
		days, err := store.Days(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusNotFound, err)
			return
		}
		writeJSON(w, http.StatusOK, days)
	})
	mux.HandleFunc("GET /api/plants/{id}/days/{date}", func(w http.ResponseWriter, r *http.Request) {
		day, err := store.Day(r.PathValue("id"), r.PathValue("date"))
		if err != nil {
			writeError(w, http.StatusNotFound, err)
			return
		}
		writeJSON(w, http.StatusOK, day)
	})
	mux.HandleFunc("GET /api/plants/{id}/periods", func(w http.ResponseWriter, r *http.Request) {
		periods, err := store.Periods(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusNotFound, err)
			return
		}
		writeJSON(w, http.StatusOK, periods)
	})
	mux.HandleFunc("GET /api/plants/{id}/months/{month}", func(w http.ResponseWriter, r *http.Request) {
		view, err := store.MonthDays(r.PathValue("id"), r.PathValue("month"))
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, view)
	})
	mux.HandleFunc("GET /api/plants/{id}/years/{year}", func(w http.ResponseWriter, r *http.Request) {
		view, err := store.YearMonths(r.PathValue("id"), r.PathValue("year"))
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, view)
	})
	mux.HandleFunc("GET /api/plants/{id}/years", func(w http.ResponseWriter, r *http.Request) {
		view, err := store.YearTotals(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusNotFound, err)
			return
		}
		writeJSON(w, http.StatusOK, view)
	})
	mux.HandleFunc("GET /api/plants/{id}/lifetime", func(w http.ResponseWriter, r *http.Request) {
		view, err := store.Lifetime(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusNotFound, err)
			return
		}
		writeJSON(w, http.StatusOK, view)
	})

	if info, err := os.Stat(*webDir); err == nil && info.IsDir() {
		mux.Handle("/", spaHandler(*webDir))
	} else {
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "React build not found. Run npm install && npm run build in helios/web.", http.StatusServiceUnavailable)
		})
	}

	fmt.Printf("Helios viewer on http://%s\n", *addr)
	fmt.Printf("Reading data from %s\n", *dataDir)
	if err := http.ListenAndServe(*addr, withCORS(mux)); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func spaHandler(dir string) http.Handler {
	files := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := filepath.Join(dir, filepath.Clean(r.URL.Path))
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			files.ServeHTTP(w, r)
			return
		}
		http.ServeFile(w, r, filepath.Join(dir, "index.html"))
	})
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
