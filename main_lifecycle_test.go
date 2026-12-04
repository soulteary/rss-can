package main

import (
	"flag"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/soulteary/RSS-Can/internal/logger"
)

func captureStartup(t *testing.T, arguments ...string) (string, error) {
	t.Helper()
	out, err := os.CreateTemp(t.TempDir(), "startup.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	logger.Initialize()
	oldLevel := logger.GetLevel()
	defer logger.SetLevel(oldLevel)
	oldArgs, oldFlags, oldOut := os.Args, flag.CommandLine, os.Stdout
	defer func() { os.Args, flag.CommandLine, os.Stdout = oldArgs, oldFlags, oldOut }()
	os.Args, flag.CommandLine, os.Stdout = append([]string{"rss-can"}, arguments...), flag.NewFlagSet("rss-can", flag.ContinueOnError), out
	runErr := run()
	if _, err := out.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(out)
	if err != nil {
		t.Fatal(err)
	}
	return string(body), runErr
}

func TestDoctorReportsConfigurationWithoutEchoingInput(t *testing.T) {
	t.Setenv("RSS_JS_WORKERS", "fixture-secret-value")
	output, err := captureStartup(t, "doctor")
	if err == nil || !strings.Contains(output, "FAIL configuration:") || !strings.Contains(output, "RSS_JS_WORKERS") || strings.Contains(output, "fixture-secret-value") {
		t.Fatalf("unexpected doctor result: %q, %v", output, err)
	}
}

func TestDoctorReportsSuccessAndDependencyFailure(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("RSS_ACCESS_MODE", "standalone")
	t.Setenv("RSS_FETCH_POLICY", "trusted")
	t.Setenv("RSS_PROXY", "")
	t.Setenv("RSS_JS_WORKERS", "1")
	args := []string{"doctor", "-debug", "-rule", dir, "-memory=true", "-redis=false"}
	output, err := captureStartup(t, args...)
	if err != nil || !strings.Contains(output, "OK javascript:") || !strings.Contains(output, "OK rules:") || strings.Contains(output, "FAIL") {
		t.Fatalf("ready doctor result: %q, %v", output, err)
	}
	t.Setenv("RSS_CAN_DENO", dir+"/missing")
	output, err = captureStartup(t, args...)
	if err == nil || !strings.Contains(output, "FAIL javascript:") || strings.Contains(output, dir) {
		t.Fatalf("failed doctor result: %q, %v", output, err)
	}
}

func TestStartupRejectsMissingRuntime(t *testing.T) {
	t.Setenv("RSS_ACCESS_MODE", "standalone")
	t.Setenv("RSS_CAN_DENO", t.TempDir()+"/missing")
	if _, err := captureStartup(t, "-rule", t.TempDir(), "-memory=true", "-redis=false"); err == nil {
		t.Fatal("startup accepted a missing runtime")
	}
}
