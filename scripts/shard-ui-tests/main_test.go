package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAssignCoversEveryTestExactlyOnce(t *testing.T) {
	tests := []string{"TestA", "TestB", "TestC", "TestD", "TestE"}
	timings := map[string]float64{"TestA": 10, "TestC": 3}
	shards, _ := assign(tests, timings, 3)

	seen := make(map[string]int)
	for _, shard := range shards {
		for _, name := range shard {
			seen[name]++
		}
	}
	for _, name := range tests {
		if seen[name] != 1 {
			t.Fatalf("%s assigned %d times", name, seen[name])
		}
	}
}

func TestAssignBalancesKnownSlowTests(t *testing.T) {
	tests := []string{"TestFast10", "TestFast5", "TestFast3", "TestFast1"}
	timings := map[string]float64{
		"TestFast10": 10,
		"TestFast5":  5,
		"TestFast3":  3,
		"TestFast1":  1,
	}
	shards, loads := assign(tests, timings, 4)

	for index, shard := range shards {
		if len(shard) != 1 {
			t.Fatalf("shard %d has tests %v, want one test", index, shard)
		}
	}
	for index, load := range loads {
		if load != timings[shards[index][0]] {
			t.Fatalf("shard %d load %v does not match test %s", index, load, shards[index][0])
		}
	}
}

func TestRunPrintsAnchoredRegex(t *testing.T) {
	list := func(string) ([]string, error) {
		return []string{"TestB", "TestA"}, nil
	}
	var stdout, stderr strings.Builder
	err := run(options{total: 2, index: 0, pkg: "./internal/ui"}, &stdout, &stderr, list)
	if err != nil {
		t.Fatal(err)
	}
	if got := stdout.String(); got != "^(TestA)$\n" {
		t.Fatalf("stdout = %q", got)
	}
	if !strings.Contains(stderr.String(), "1 of 2 tests") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestRunRejectsInvalidShard(t *testing.T) {
	list := func(string) ([]string, error) { return []string{"TestA"}, nil }
	for _, opts := range []options{
		{total: 0, index: 0},
		{total: 2, index: 2},
		{total: 2, index: -1},
	} {
		var stdout, stderr strings.Builder
		if err := run(opts, &stdout, &stderr, list); err == nil {
			t.Fatalf("run(%+v) succeeded, want error", opts)
		}
	}
}

func TestLoadTimings(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "timings.json")
	if err := os.WriteFile(path, []byte(`{"TestA": 2.5}`), 0o600); err != nil {
		t.Fatal(err)
	}
	timings, err := loadTimings(path)
	if err != nil {
		t.Fatal(err)
	}
	if timings["TestA"] != 2.5 {
		t.Fatalf("timings = %v", timings)
	}
	missing, err := loadTimings(filepath.Join(dir, "missing.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(missing) != 0 {
		t.Fatalf("missing timings = %v", missing)
	}
}

func TestLoadTimingsRejectsInvalidData(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "timings.json")
	if err := os.WriteFile(path, []byte(`{"TestA": -1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadTimings(path); err == nil {
		t.Fatal("loadTimings accepted negative duration")
	}
}

func TestValidateTimingsRejectsUnknownTest(t *testing.T) {
	err := validateTimings([]string{"TestA"}, map[string]float64{"TestA": 2, "TestGone": 3})
	if err == nil || !strings.Contains(err.Error(), "TestGone") {
		t.Fatalf("err = %v, want stale key error", err)
	}
	if err := validateTimings([]string{"TestA"}, map[string]float64{"TestA": 2}); err != nil {
		t.Fatalf("valid timings failed: %v", err)
	}
}

func TestUpdateTimingsFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "timings.json")
	if err := os.WriteFile(path, []byte(`{"TestOld": 9}`), 0o600); err != nil {
		t.Fatal(err)
	}
	input := strings.NewReader(`{"Action":"pass","Test":"TestSlow","Elapsed":2.456}
{"Action":"pass","Test":"TestFast","Elapsed":0.2}
{"Action":"pass","Test":"TestSlow/sub","Elapsed":5}
{"Action":"fail","Test":"TestBroken","Elapsed":3}
`)
	if err := updateTimingsFile(input, path); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := "{\n  \"TestSlow\": 2.46\n}\n"; string(data) != want {
		t.Fatalf("timings = %q, want %q", data, want)
	}
}

func TestUpdateTimingsFileRejectsEmptyInput(t *testing.T) {
	for name, input := range map[string]string{
		"empty":     "",
		"no passes": `{"Action":"fail","Test":"TestA","Elapsed":3}` + "\n",
		"too fast":  `{"Action":"pass","Test":"TestFast","Elapsed":0.1}` + "\n",
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "timings.json")
			original := `{"TestKeep": 2}` + "\n"
			if err := os.WriteFile(path, []byte(original), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := updateTimingsFile(strings.NewReader(input), path); err == nil {
				t.Fatal("updateTimingsFile accepted empty timings")
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(data) != original {
				t.Fatalf("file changed to %q, want %q", data, original)
			}
		})
	}
}

func TestParseTimingsUsesWallTimeForParallelSubtests(t *testing.T) {
	input := strings.NewReader(`{"Time":"2026-01-01T00:00:00Z","Action":"run","Test":"TestParallel"}
{"Time":"2026-01-01T00:00:01Z","Action":"run","Test":"TestParallel/a"}
{"Time":"2026-01-01T00:00:10Z","Action":"pass","Test":"TestParallel/a","Elapsed":9}
{"Time":"2026-01-01T00:00:10Z","Action":"pass","Test":"TestParallel","Elapsed":0.01}
`)
	timings, err := parseTimings(input)
	if err != nil {
		t.Fatal(err)
	}
	if timings["TestParallel"] != 10 {
		t.Fatalf("TestParallel = %v, want 10", timings["TestParallel"])
	}
	if _, ok := timings["TestParallel/a"]; ok {
		t.Fatal("subtest leaked into timings")
	}
}
