package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"
)

func TestMain(m *testing.M) {
	if role := os.Getenv("RUNA_SINGLE_ROLE"); role != "" {
		var args []string
		if raw := os.Getenv("RUNA_SINGLE_ARGS"); raw != "" {
			if err := json.Unmarshal([]byte(raw), &args); err != nil {
				os.Stderr.WriteString(err.Error())
				os.Exit(2)
			}
		}
		os.Exit(runSingleRole(role, os.Getenv("RUNA_SINGLE_NAME"), os.Getenv("RUNA_SINGLE_READY"),
			os.Getenv("RUNA_SINGLE_OUT"), args))
	}
	os.Exit(m.Run())
}

func TestSingleInstanceForwarding(t *testing.T) {
	dir := t.TempDir()
	wantDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	name := "Runa Ticket 327 Single " + strconv.Itoa(os.Getpid())
	ready, primaryOut := filepath.Join(dir, "ready.json"), filepath.Join(dir, "primary.json")
	secondaryOut := filepath.Join(dir, "secondary.json")
	args := []string{"notes/中文 文档.md", ".", "-after-dash.md"}

	primary := exec.Command(os.Args[0], "-test.run=^$")
	primary.Dir = dir
	primary.Env = append(os.Environ(), "RUNA_SINGLE_ROLE=primary", "RUNA_SINGLE_NAME="+name,
		"RUNA_SINGLE_READY="+ready, "RUNA_SINGLE_OUT="+primaryOut)
	if err := primary.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { if primary.Process != nil { _ = primary.Process.Kill() } }()
	if err := waitFile(ready, 5*time.Second); err != nil {
		t.Fatal(err)
	}

	secondary := exec.Command(os.Args[0], "-test.run=^$")
	secondary.Dir = dir
	secondary.Env = append(os.Environ(), "RUNA_SINGLE_ROLE=secondary", "RUNA_SINGLE_NAME="+name,
		"RUNA_SINGLE_OUT="+secondaryOut, "RUNA_SINGLE_ARGS="+mustJSON(t, args))
	if output, err := secondary.CombinedOutput(); err != nil {
		t.Fatalf("secondary: %v\n%s", err, output)
	}
	if err := waitFile(primaryOut, 5*time.Second); err != nil {
		t.Fatal(err)
	}
	_ = primary.Wait()

	var primaryReport, secondaryReport singleReport
	readJSON(t, primaryOut, &primaryReport)
	readJSON(t, secondaryOut, &secondaryReport)
	if !primaryReport.Locked || !primaryReport.Received || primaryReport.TimedOut {
		t.Fatalf("primary report = %+v", primaryReport)
	}
	if !reflect.DeepEqual(primaryReport.Args, args) {
		t.Fatalf("forwarded args = %#v, want %#v", primaryReport.Args, args)
	}
	if primaryReport.WorkingDir != wantDir {
		t.Fatalf("forwarded workingDir = %q, want %q", primaryReport.WorkingDir, wantDir)
	}
	if secondaryReport.Locked {
		t.Fatalf("secondary acquired the lock: %+v", secondaryReport)
	}
	if !reflect.DeepEqual(secondaryReport.Args, args) || secondaryReport.WorkingDir != wantDir {
		t.Fatalf("secondary report = %+v", secondaryReport)
	}
}

func waitFile(path string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		if _, err := os.Stat(path); err == nil {
			return nil
		}
		if time.Now().After(deadline) {
			return os.ErrDeadlineExceeded
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func readJSON(t *testing.T, path string, value any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, value); err != nil {
		t.Fatal(err)
	}
}

func mustJSON(t *testing.T, value any) string {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

type singleReport struct {
	Locked bool `json:"locked"`; Args []string `json:"args,omitempty"`; WorkingDir string `json:"workingDir,omitempty"`
	Received bool `json:"received"`; TimedOut bool `json:"timed_out"`
}

func runSingleRole(role, name, ready, out string, args []string) int {
	if name == "" { name = "Runa Single Instance Test" }
	if out == "" { fmt.Fprintln(os.Stderr, "runa: --single-instance-out is required"); return 2 }
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyProhibited)
	mygo.App.SetName(name)
	if role == "secondary" {
		os.Args = append([]string{os.Args[0]}, args...)
		locked := mygo.App.RequestSingleInstanceLock()
		wd, _ := os.Getwd()
		if err := writeJSON(out, singleReport{Locked: locked, Args: args, WorkingDir: wd}); err != nil {
			fmt.Fprintf(os.Stderr, "runa: report: %v\n", err); return 1
		}
		return 0
	}
	if role != "primary" { fmt.Fprintf(os.Stderr, "runa: unknown single-instance role %q\n", role); return 2 }
	return runSinglePrimary(name, ready, out)
}

func runSinglePrimary(name, ready, out string) int {
	locked := mygo.App.RequestSingleInstanceLock()
	var mu sync.Mutex
	var received, timedOut bool
	var forward []string
	var wd string
	report := func() singleReport {
		mu.Lock(); defer mu.Unlock()
		return singleReport{Locked: locked, Args: forward, WorkingDir: wd, Received: received, TimedOut: timedOut}
	}
	write := func() { _ = writeJSON(out, report()) }
	if !locked { write(); return 0 }
	mygo.App.OnSecondInstance(func(args []string, workingDir string) {
		mu.Lock(); received, forward, wd = true, append([]string(nil), args...), workingDir; mu.Unlock()
		write(); mygo.App.Quit()
	})
	if ready != "" { _ = writeJSON(ready, map[string]any{"pid": os.Getpid(), "name": name, "locked": locked}) }
	time.AfterFunc(10*time.Second, func() {
		mu.Lock(); if !received { timedOut = true }; mu.Unlock()
		write(); mygo.App.Quit()
	})
	_ = mygo.App.Run()
	write()
	return 0
}

func writeJSON(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil { return err }
	if err := os.WriteFile(path+".tmp", append(data, '\n'), 0o644); err != nil { return err }
	return os.Rename(path+".tmp", path)
}
