package main

import (
	"encoding/json"
	"flag"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func runBenchmarkFixture(t *testing.T, options ...string) benchmarkResult {
	t.Helper()
	workingDir, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(workingDir)
	output, err := os.CreateTemp(t.TempDir(), "benchmark.json")
	if err != nil {
		t.Fatal(err)
	}
	defer output.Close()
	args, flags, stdout := os.Args, flag.CommandLine, os.Stdout
	t.Cleanup(func() { os.Args, flag.CommandLine, os.Stdout = args, flags, stdout })
	os.Args, flag.CommandLine, os.Stdout = append([]string{"bench-jssdk"}, options...), flag.NewFlagSet("bench-jssdk", flag.ContinueOnError), output
	main()
	if _, err := output.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	var result benchmarkResult
	if err := json.NewDecoder(output).Decode(&result); err != nil {
		t.Fatal(err)
	}
	return result
}

type benchmarkResult struct {
	Workload string    `json:"workload"`
	Count    int       `json:"n"`
	Warmup   int       `json:"warmup"`
	Wall     float64   `json:"wall_s"`
	Interval float64   `json:"interval_ms"`
	Mean     float64   `json:"mean_execution_ms"`
	Samples  []float64 `json:"latencies_ms"`
}

func TestBenchmarkSamplesDescribeMeasuredRequests(t *testing.T) {
	for _, workload := range []string{"minimal", "rules", "date", "deno-startup"} {
		t.Run(workload, func(t *testing.T) {
			result := runBenchmarkFixture(t, "-workload", workload, "-n", "2", "-warmup", "1")
			if result.Workload != workload || result.Count != 2 || result.Warmup != 1 || result.Wall <= 0 || len(result.Samples) != 2 {
				t.Fatalf("unexpected sample report: %+v", result)
			}
			for _, sample := range result.Samples {
				if sample <= 0 {
					t.Fatalf("non-positive sample: %+v", result.Samples)
				}
			}
		})
	}
}

func TestBenchmarkSustainedReportKeepsNoSamples(t *testing.T) {
	result := runBenchmarkFixture(t, "-workload", "minimal", "-duration", (30 * time.Millisecond).String(), "-interval", "5ms", "-warmup", "1")
	if result.Workload != "minimal" || result.Count < 1 || result.Warmup != 1 || result.Wall <= 0 || result.Interval != 5 || result.Mean <= 0 || len(result.Samples) != 0 {
		t.Fatalf("unexpected sustained report: %+v", result)
	}
}
