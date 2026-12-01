package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"cwatch/internal/schedule"
)

type jobRunner struct {
	calls  []string
	err    error
	stderr string
}

func (r *jobRunner) Run(_ context.Context, _ string, args ...string) (string, string, error) {
	r.calls = append(r.calls, args...)
	return "", r.stderr, r.err
}

func TestParseAt(t *testing.T) {
	cases := map[string]time.Time{
		"+90m":                 now.Add(90 * time.Minute),
		"2026-12-03 09:07":     time.Date(2026, 12, 3, 9, 7, 0, 0, time.UTC),
		"2026-12-03T09:07:00Z": time.Date(2026, 12, 3, 9, 7, 0, 0, time.UTC),
	}
	for in, want := range cases {
		got, err := ParseAt(in, now)
		if err != nil || !got.Equal(want) {
			t.Errorf("ParseAt(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, bad := range []string{"+-1h", "tomorrow", ""} {
		if _, err := ParseAt(bad, now); err == nil {
			t.Errorf("ParseAt(%q) accepted a bad time", bad)
		}
	}
}

func TestScheduleAddRejectsPastTime(t *testing.T) {
	env, _, _, _, errb := testEnv(t)
	code := env.ScheduleAdd(ScheduleAddOptions{At: "2026-09-27 11:00", Dir: t.TempDir(), Prompt: "x"})
	if code != ExitUsage || !strings.Contains(errb.String(), "not in the future") {
		t.Fatalf("code = %d, stderr = %q", code, errb.String())
	}
}

func TestRunDueSchedulesOpensWindowThatExecsTheJob(t *testing.T) {
	env, _, _, _, _ := testEnv(t)
	if code := env.ScheduleAdd(ScheduleAddOptions{At: "+1h", Dir: t.TempDir(), Prompt: "run the check"}); code != ExitOK {
		t.Fatalf("add code = %d", code)
	}
	r := &jobRunner{}
	if err := env.RunDueSchedules(context.Background(), r); err != nil || len(r.calls) != 0 {
		t.Fatalf("before the time: err = %v, calls = %v", err, r.calls)
	}
	env.Now = func() time.Time { return now.Add(time.Hour) }
	if err := env.RunDueSchedules(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	jobs, _ := env.book().List()
	want := "/opt/cwatch/bin/cwatch --state-dir " + env.StateDir + " schedule exec " + jobs[0].ID
	if len(r.calls) != 1 || r.calls[0] != want {
		t.Fatalf("window command = %v; want %q", r.calls, want)
	}
}

func TestRunDueSchedulesMarksFailedJob(t *testing.T) {
	env, _, _, _, _ := testEnv(t)
	env.ScheduleAdd(ScheduleAddOptions{At: "+1m", Dir: t.TempDir(), Prompt: "x"})
	env.Now = func() time.Time { return now.Add(time.Minute) }
	err := env.RunDueSchedules(context.Background(), &jobRunner{err: errors.New("exit 1"), stderr: "iTerm2 got an error"})
	jobs, _ := env.book().List()
	if err == nil || jobs[0].State != schedule.Failed || jobs[0].Error != "iTerm2 got an error" {
		t.Fatalf("err = %v, job = %+v", err, jobs[0])
	}
}

func TestScheduleExecRunsClaudeInLoginShell(t *testing.T) {
	env, _, _, _, _ := testEnv(t)
	dir := t.TempDir()
	env.ScheduleAdd(ScheduleAddOptions{At: "+1m", Dir: dir, Prompt: "say 'hi'\nthen stop", Resume: "abc"})
	jobs, _ := env.book().List()
	env.Getenv = func(k string) string {
		if k == "SHELL" {
			return "/bin/bash"
		}
		return ""
	}
	var argv []string
	env.Exec = func(_ string, a []string, _ []string) error { argv = a; return nil }
	if code := env.ScheduleExec(jobs[0].ID); code != ExitOK {
		t.Fatalf("exec code = %d", code)
	}
	want := []string{"/bin/bash", "-l", "-i", "-c", `cd -- "$1" && shift && exec claude "$@"`, "claude", dir, "--resume", "abc", "say 'hi'\nthen stop"}
	if !slices.Equal(argv, want) {
		t.Fatalf("argv = %q; want %q", argv, want)
	}
}
