package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestServerLogsGoToStdout(t *testing.T) {
	if os.Getenv("POCKETMARK_TEST_RUN_MAIN") == "1" {
		// Child process: conflicting recovery flags fail before any database is opened.
		os.Args = []string{"pocketmark", "-reset-mfa", "-reset-account"}
		flag.CommandLine = flag.NewFlagSet("pocketmark", flag.ContinueOnError)
		main()
		return // main() must have exited; returning makes the parent fail on exit code 0.
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestServerLogsGoToStdout$")
	cmd.Env = append(os.Environ(), "POCKETMARK_TEST_RUN_MAIN=1")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	exit, ok := err.(*exec.ExitError)
	if !ok || exit.ExitCode() == 0 {
		t.Fatalf("subprocess error = %v, want a non-zero exit; stdout=%q stderr=%q", err, stdout.String(), stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
	found := false
	for _, line := range strings.Split(stdout.String(), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var record map[string]any
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatalf("stdout line is not a JSON object: %q: %v", line, err)
		}
		if record["event"] == "process_failed" && record["level"] == "FATAL" {
			found = true
		}
	}
	if !found {
		t.Fatalf("stdout has no FATAL process_failed record: %q", stdout.String())
	}
}
