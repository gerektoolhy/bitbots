package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"helios/internal/curlcmd"
	"helios/internal/download"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("helios", flag.ContinueOnError)
	fs.SetOutput(stderr)
	outDir := fs.String("out", "data", "directory for downloaded plant data")
	curlFile := fs.String("curl-file", "", "read the curl command from a file instead of prompting")
	start := fs.String("start", "", "oldest day to download (YYYY-MM-DD); default is plant first generation day")
	end := fs.String("end", "", "newest day to download (YYYY-MM-DD); default is today in the plant timezone")
	workers := fs.Int("workers", 1, "number of days to download at once")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	raw, err := readCurl(*curlFile, stdin, stdout)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	req, err := curlcmd.Parse(raw)
	if err != nil {
		fmt.Fprintf(stderr, "could not parse curl: %v\n", err)
		return 1
	}

	result, err := download.Run(req, download.Options{
		OutDir:   *outDir,
		StartDay: *start,
		EndDay:   *end,
		Workers:  *workers,
	})
	if result != nil {
		fmt.Fprintf(stdout, "\nSaved %d day(s), skipped %d, failed %d\n", result.Saved, result.Skipped, len(result.Failed))
		fmt.Fprintf(stdout, "Data folder: %s\n", result.PlantDir)
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if result != nil && len(result.Failed) > 0 {
		fmt.Fprintf(stderr, "failed days: %s\n", strings.Join(result.Failed, ", "))
		return 1
	}
	return 0
}

func readCurl(path string, stdin io.Reader, stdout io.Writer) (string, error) {
	if path != "" {
		b, err := os.ReadFile(path)
		if err != nil {
			return "", err
		}
		return string(b), nil
	}

	fmt.Fprintln(stdout, "Paste a fresh SolisCloud curl command.")
	fmt.Fprintln(stdout, "Finish with an empty line.")
	fmt.Fprintln(stdout)

	scanner := bufio.NewScanner(stdin)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	var lines []string
	for scanner.Scan() {
		line := scanner.Text()
		if strings.TrimSpace(line) == "" {
			if len(lines) > 0 {
				break
			}
			continue
		}
		lines = append(lines, line)
	}
	if err := scanner.Err(); err != nil {
		return "", err
	}
	if len(lines) == 0 {
		return "", fmt.Errorf("no curl command provided")
	}
	return strings.Join(lines, "\n"), nil
}
