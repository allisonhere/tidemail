// Command shard-ui-tests prints a go test -run regexp for one shard of the UI tests.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

const (
	defaultWeight  = 0.5
	slowTestCutoff = 1.0
)

var testNamePattern = regexp.MustCompile(`^Test[A-Za-z0-9_]*$`)

type options struct {
	total     int
	index     int
	pkg       string
	timings   string
	writePath string
}

type testLister func(pkg string) ([]string, error)

type testEvent struct {
	Time    string
	Action  string
	Test    string
	Elapsed float64
}

func main() {
	var opts options
	flag.IntVar(&opts.total, "total", 0, "number of shards")
	flag.IntVar(&opts.index, "index", 0, "zero-based shard index")
	flag.StringVar(&opts.pkg, "package", "./internal/ui", "package to list tests from")
	flag.StringVar(&opts.timings, "timings", "scripts/ui-test-timings.json", "JSON map of test name to measured seconds")
	flag.StringVar(&opts.writePath, "update-timings", "", "read go test -json from stdin and write slow-test timings to this path")
	flag.Parse()

	if opts.writePath != "" {
		if err := updateTimingsFile(os.Stdin, opts.writePath); err != nil {
			fmt.Fprintln(os.Stderr, "shard-ui-tests:", err)
			os.Exit(1)
		}
		return
	}

	var stdout, stderr strings.Builder
	if err := run(opts, &stdout, &stderr, listTests); err != nil {
		fmt.Fprintln(os.Stderr, "shard-ui-tests:", err)
		os.Exit(1)
	}
	if stderr.Len() > 0 {
		fmt.Fprint(os.Stderr, stderr.String())
	}
	fmt.Print(stdout.String())
}

func run(opts options, stdout, stderr io.Writer, list testLister) error {
	if opts.total < 1 {
		return errors.New("-total must be at least 1")
	}
	if opts.index < 0 || opts.index >= opts.total {
		return errors.New("-index must be between 0 and -total-1")
	}
	tests, err := list(opts.pkg)
	if err != nil {
		return err
	}
	timings, err := loadTimings(opts.timings)
	if err != nil {
		return err
	}
	if err := validateTimings(tests, timings); err != nil {
		return err
	}
	shards, loads := assign(tests, timings, opts.total)
	shard := shards[opts.index]
	if _, err := fmt.Fprintf(stderr, "shard %d/%d: %d of %d tests, estimated %.1fs\n",
		opts.index, opts.total, len(shard), len(tests), loads[opts.index]); err != nil {
		return err
	}
	if len(shard) == 0 {
		_, err := fmt.Fprintln(stdout, "^$")
		return err
	}
	_, err = fmt.Fprintf(stdout, "^(%s)$\n", strings.Join(shard, "|"))
	return err
}

func listTests(pkg string) ([]string, error) {
	cmd := exec.Command("go", "test", pkg, "-list", "^Test")
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go test -list in %s: %w: %s", pkg, err, strings.TrimSpace(stderr.String()))
	}
	seen := make(map[string]struct{})
	for _, line := range strings.Split(string(out), "\n") {
		name := strings.TrimSpace(line)
		if testNamePattern.MatchString(name) {
			seen[name] = struct{}{}
		}
	}
	if len(seen) == 0 {
		return nil, fmt.Errorf("no tests found in %s", pkg)
	}
	tests := make([]string, 0, len(seen))
	for name := range seen {
		tests = append(tests, name)
	}
	sort.Strings(tests)
	return tests, nil
}

func loadTimings(path string) (map[string]float64, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]float64{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read timings: %w", err)
	}
	var timings map[string]float64
	if err := json.Unmarshal(data, &timings); err != nil {
		return nil, fmt.Errorf("parse timings: %w", err)
	}
	for name, seconds := range timings {
		if seconds < 0 {
			return nil, fmt.Errorf("timing for %s must not be negative", name)
		}
	}
	return timings, nil
}

func validateTimings(tests []string, timings map[string]float64) error {
	known := make(map[string]struct{}, len(tests))
	for _, name := range tests {
		known[name] = struct{}{}
	}
	var stale []string
	for name := range timings {
		if _, ok := known[name]; !ok {
			stale = append(stale, name)
		}
	}
	if len(stale) > 0 {
		sort.Strings(stale)
		return fmt.Errorf("timings contain tests not in package: %s", strings.Join(stale, ", "))
	}
	return nil
}

func updateTimingsFile(input io.Reader, path string) error {
	timings, err := parseTimings(input)
	if err != nil {
		return err
	}
	if len(timings) == 0 {
		return errors.New("no passing tests with measured duration in go test -json input")
	}
	data, err := json.MarshalIndent(timings, "", "  ")
	if err != nil {
		return fmt.Errorf("encode timings: %w", err)
	}
	data = append(data, '\n')
	if err := writeFileAtomic(path, data); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "wrote %d timings to %s\n", len(timings), path)
	return nil
}

func writeFileAtomic(path string, data []byte) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".shard-ui-timings-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp timings: %w", err)
	}
	tempPath := file.Name()
	defer func() { _ = os.Remove(tempPath) }()
	if err := file.Chmod(0o644); err != nil {
		_ = file.Close()
		return fmt.Errorf("chmod temp timings: %w", err)
	}
	if _, err := file.Write(data); err != nil {
		_ = file.Close()
		return fmt.Errorf("write temp timings: %w", err)
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return fmt.Errorf("sync temp timings: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close temp timings: %w", err)
	}
	if err := os.Rename(tempPath, path); err != nil {
		return fmt.Errorf("replace timings: %w", err)
	}
	return nil
}

func parseTimings(input io.Reader) (map[string]float64, error) {
	decoder := json.NewDecoder(input)
	starts := make(map[string]time.Time)
	timings := make(map[string]float64)
	for {
		var event testEvent
		if err := decoder.Decode(&event); err != nil {
			if errors.Is(err, io.EOF) {
				return timings, nil
			}
			return nil, fmt.Errorf("decode go test -json: %w", err)
		}
		if event.Test == "" || strings.Contains(event.Test, "/") {
			continue
		}
		eventTime, timeErr := time.Parse(time.RFC3339Nano, event.Time)
		switch event.Action {
		case "run":
			if timeErr == nil {
				starts[event.Test] = eventTime
			}
		case "pass":
			seconds := event.Elapsed
			// A parent test with parallel subtests reports a small Elapsed value
			// of its own; its wall time is the distance from run to pass.
			if start, ok := starts[event.Test]; ok && timeErr == nil && eventTime.After(start) {
				if wall := eventTime.Sub(start).Seconds(); wall > seconds {
					seconds = wall
				}
			}
			if seconds < slowTestCutoff {
				continue
			}
			timings[event.Test] = math.Round(seconds*100) / 100
		}
	}
}

func assign(tests []string, timings map[string]float64, total int) ([][]string, []float64) {
	loads := make([]float64, total)
	shards := make([][]string, total)
	ordered := append([]string(nil), tests...)
	sort.SliceStable(ordered, func(i, j int) bool {
		left := weight(ordered[i], timings)
		right := weight(ordered[j], timings)
		if left != right {
			return left > right
		}
		return ordered[i] < ordered[j]
	})
	for _, name := range ordered {
		index := 0
		for i := 1; i < total; i++ {
			if loads[i] < loads[index] ||
				(loads[i] == loads[index] && len(shards[i]) < len(shards[index])) {
				index = i
			}
		}
		shards[index] = append(shards[index], name)
		loads[index] += weight(name, timings)
	}
	for _, shard := range shards {
		sort.Strings(shard)
	}
	return shards, loads
}

func weight(name string, timings map[string]float64) float64 {
	if seconds, ok := timings[name]; ok {
		return seconds
	}
	return defaultWeight
}
