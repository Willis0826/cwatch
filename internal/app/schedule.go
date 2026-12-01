package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"time"

	"cwatch/internal/schedule"
	"cwatch/internal/terminal"
	"cwatch/internal/textutil"
)

// ScheduleInterval is how often the menu bar agent starts the due jobs.
const ScheduleInterval = 30 * time.Second

// openJobScript opens a new iTerm2 window that runs one command. It does not
// activate iTerm2, so a job does not take the focus from the user.
const openJobScript = `
on run argv
tell application id "com.googlecode.iterm2"
create window with default profile command (item 1 of argv)
end tell
end run
`

// localLayouts are the accepted forms of a local start time.
var localLayouts = []string{"2006-01-02T15:04", "2006-01-02 15:04", "2006-01-02T15:04:05", "2006-01-02 15:04:05"}

// ParseAt reads a start time: "+90m" or "+2h" (from now), an RFC 3339 time,
// or a local time such as "2026-12-03 09:00".
func ParseAt(s string, now time.Time) (time.Time, error) {
	s = strings.TrimSpace(s)
	if rest, ok := strings.CutPrefix(s, "+"); ok {
		d, err := time.ParseDuration(rest)
		if err != nil || d <= 0 {
			return time.Time{}, fmt.Errorf("the duration %q is not valid; use for example +90m or +2h", s)
		}
		return now.Add(d), nil
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, nil
	}
	for _, layout := range localLayouts {
		if t, err := time.ParseInLocation(layout, s, now.Location()); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("the time %q is not valid; use +2h, 2026-12-03 09:00, or an RFC 3339 time", s)
}

// ScheduleAddOptions holds the arguments of "cwatch schedule add".
type ScheduleAddOptions struct {
	At         string
	Dir        string
	Prompt     string
	PromptFile string
	Resume     string
}

// ScheduleAdd stores a new job.
func (e *Env) ScheduleAdd(o ScheduleAddOptions) int {
	now := e.Now()
	at, err := ParseAt(o.At, now)
	if err != nil {
		return e.fail(err, ExitUsage)
	}
	if !at.After(now) {
		return e.fail(fmt.Errorf("the time %s is not in the future", at.Format(time.RFC3339)), ExitUsage)
	}
	prompt := o.Prompt
	if o.PromptFile != "" {
		if prompt != "" {
			return e.fail(errors.New("give --prompt or --prompt-file, not both"), ExitUsage)
		}
		b, err := os.ReadFile(o.PromptFile)
		if err != nil {
			return e.fail(err, ExitError)
		}
		prompt = string(b)
	}
	dir := o.Dir
	if dir == "" {
		if dir, err = os.Getwd(); err != nil {
			return e.fail(err, ExitError)
		}
	}
	if dir, err = filepath.Abs(dir); err != nil {
		return e.fail(err, ExitError)
	}
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		return e.fail(fmt.Errorf("the directory %q does not exist", dir), ExitUsage)
	}
	j, err := e.book().Add(schedule.Job{At: at.UTC(), Dir: dir, Prompt: prompt, Resume: o.Resume, CreatedAt: now.UTC()})
	if err != nil {
		return e.fail(err, ExitUsage)
	}
	fmt.Fprintf(e.Stdout, "Scheduled job %s for %s in %s.\n", j.ID, j.At.In(now.Location()).Format("2006-01-02 15:04 MST"), j.Dir)
	fmt.Fprintln(e.Stdout, "The menu bar agent starts the job. Keep the Mac on and logged in.")
	return ExitOK
}

// ScheduleList writes the jobs. Without all, it writes only the pending jobs.
func (e *Env) ScheduleList(all bool) int {
	jobs, err := e.book().List()
	if err != nil {
		return e.fail(err, ExitError)
	}
	loc := e.Now().Location()
	tw := tabwriter.NewWriter(e.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tAT\tSTATE\tDIR\tPROMPT")
	n := 0
	for _, j := range jobs {
		if !all && j.State != schedule.Pending {
			continue
		}
		n++
		st := string(j.State)
		if j.Error != "" {
			st += ": " + textutil.OneLine(j.Error, 40)
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", j.ID, j.At.In(loc).Format("2006-01-02 15:04"), st, j.Dir, textutil.OneLine(j.Prompt, 50))
	}
	if n == 0 {
		fmt.Fprintln(e.Stdout, "No scheduled jobs.")
		return ExitOK
	}
	tw.Flush()
	return ExitOK
}

// ScheduleRemove deletes a job.
func (e *Env) ScheduleRemove(id string) int {
	j, err := e.book().Remove(id)
	if err != nil {
		return e.fail(fmt.Errorf("%w: %s", err, id), ExitError)
	}
	fmt.Fprintf(e.Stdout, "Removed job %s.\n", j.ID)
	return ExitOK
}

// RunDueSchedules opens one iTerm2 window for each due job. The window runs
// "cwatch schedule exec <id>". A job that cannot open is marked as failed.
func (e *Env) RunDueSchedules(ctx context.Context, runner terminal.Runner) error {
	b := e.book()
	due, err := b.Claim(e.Now().UTC())
	if err != nil || len(due) == 0 {
		return err
	}
	exe, err := e.Executable()
	if err != nil {
		return err
	}
	var errs []error
	for _, j := range due {
		cmd := ShellQuote([]string{exe, "--state-dir", e.StateDir, "schedule", "exec", j.ID})
		_, stderr, err := runner.Run(ctx, openJobScript, cmd)
		if err == nil {
			continue
		}
		if stderr != "" {
			err = errors.New(textutil.OneLine(stderr, 200))
		}
		errs = append(errs, fmt.Errorf("scheduled job %s: %w", j.ID, err))
		_ = b.Fail(j.ID, err.Error())
	}
	return errors.Join(errs...)
}

// ScheduleExec replaces this process with Claude Code for one job. It runs
// claude in the job directory in a login shell of the user, so claude gets
// the same PATH and environment as in a terminal.
func (e *Env) ScheduleExec(id string) int {
	j, err := e.book().Get(id)
	if err != nil {
		return e.fail(fmt.Errorf("%w: %s", err, id), ExitError)
	}
	shell := e.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/zsh"
	}
	argv := []string{shell, "-l", "-i", "-c", `cd -- "$1" && shift && exec claude "$@"`, "claude", j.Dir}
	if j.Resume != "" {
		argv = append(argv, "--resume", j.Resume)
	}
	argv = append(argv, j.Prompt)
	fmt.Fprintf(e.Stdout, "cwatch: scheduled job %s (due %s) in %s\n", j.ID, j.At.In(e.Now().Location()).Format("2006-01-02 15:04"), j.Dir)
	if err := e.Exec(shell, argv, os.Environ()); err != nil {
		return e.fail(err, ExitError)
	}
	return ExitOK
}

// Schedules returns all jobs, the next job first.
func (e *Env) Schedules() ([]schedule.Job, error) { return e.book().List() }

func (e *Env) book() schedule.Book { return schedule.Book{Dir: e.StateDir} }

func (e *Env) fail(err error, code int) int {
	fmt.Fprintln(e.Stderr, "cwatch:", err)
	return code
}
