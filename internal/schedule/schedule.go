// Package schedule keeps the scheduled Claude Code jobs. A job starts a
// Claude Code session in a directory at a set time. The menu bar agent
// starts the due jobs.
package schedule

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
)

// File is the name of the job file in the state directory.
const File = "schedules.json"

const lockFile = "schedules.lock"

// MaxPrompt is the largest prompt that a job can hold, in bytes.
const MaxPrompt = 64 * 1024

// Retention is how long a started or failed job stays in the file.
const Retention = 30 * 24 * time.Hour

// State is the state of a job.
type State string

// The states of a job.
const (
	Pending State = "pending"
	Started State = "started"
	Failed  State = "failed"
)

// ErrNotFound means that no job matches an identifier.
var ErrNotFound = errors.New("job not found")

// ErrAmbiguous means that an identifier prefix matches more than one job.
var ErrAmbiguous = errors.New("job identifier is ambiguous")

// Job is one scheduled Claude Code session.
type Job struct {
	ID        string    `json:"id"`
	At        time.Time `json:"at"`
	Dir       string    `json:"dir"`
	Prompt    string    `json:"prompt"`
	Resume    string    `json:"resume,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	State     State     `json:"state"`
	StartedAt time.Time `json:"started_at,omitzero"`
	Error     string    `json:"error,omitempty"`
}

// Book reads and writes the job file of one state directory. Each change
// holds an exclusive lock, so the CLI and the menu bar agent can both write.
type Book struct {
	Dir string
}

// List returns all jobs, sorted by start time.
func (b Book) List() ([]Job, error) {
	var out []Job
	err := b.update(func(jobs []Job) ([]Job, bool, error) {
		out = jobs
		return jobs, false, nil
	})
	return out, err
}

// Add stores a new pending job and returns it with its identifier.
func (b Book) Add(j Job) (Job, error) {
	if len(j.Prompt) > MaxPrompt {
		return Job{}, fmt.Errorf("the prompt has %d bytes; the limit is %d", len(j.Prompt), MaxPrompt)
	}
	if strings.TrimSpace(j.Prompt) == "" {
		return Job{}, errors.New("the prompt is empty")
	}
	if !filepath.IsAbs(j.Dir) {
		return Job{}, fmt.Errorf("the directory %q is not absolute", j.Dir)
	}
	j.ID, j.State = newID(), Pending
	err := b.update(func(jobs []Job) ([]Job, bool, error) {
		return append(jobs, j), true, nil
	})
	return j, err
}

// Remove deletes the job that id or a unique prefix of id identifies.
func (b Book) Remove(id string) (Job, error) {
	var removed Job
	err := b.update(func(jobs []Job) ([]Job, bool, error) {
		i, err := find(jobs, id)
		if err != nil {
			return nil, false, err
		}
		removed = jobs[i]
		return append(jobs[:i], jobs[i+1:]...), true, nil
	})
	return removed, err
}

// Get returns the job that id or a unique prefix of id identifies.
func (b Book) Get(id string) (Job, error) {
	jobs, err := b.List()
	if err != nil {
		return Job{}, err
	}
	i, err := find(jobs, id)
	if err != nil {
		return Job{}, err
	}
	return jobs[i], nil
}

// Claim marks the pending jobs that are due at now as started and returns
// them. A claimed job never starts again. Claim also removes the started
// and failed jobs that are older than Retention.
func (b Book) Claim(now time.Time) ([]Job, error) {
	var due []Job
	err := b.update(func(jobs []Job) ([]Job, bool, error) {
		kept := jobs[:0]
		changed := false
		for _, j := range jobs {
			if j.State != Pending && now.Sub(j.At) > Retention {
				changed = true
				continue
			}
			if j.State == Pending && !j.At.After(now) {
				j.State, j.StartedAt = Started, now
				due = append(due, j)
				changed = true
			}
			kept = append(kept, j)
		}
		return kept, changed, nil
	})
	return due, err
}

// Fail records that a claimed job could not start.
func (b Book) Fail(id string, msg string) error {
	return b.update(func(jobs []Job) ([]Job, bool, error) {
		i, err := find(jobs, id)
		if err != nil {
			return nil, false, err
		}
		jobs[i].State, jobs[i].Error = Failed, msg
		return jobs, true, nil
	})
}

// update runs fn on the jobs under the lock. When fn reports a change,
// update writes the jobs to a temporary file and renames it.
func (b Book) update(fn func([]Job) ([]Job, bool, error)) error {
	if err := os.MkdirAll(b.Dir, 0o700); err != nil {
		return err
	}
	lock, err := os.OpenFile(filepath.Join(b.Dir, lockFile), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	jobs, err := b.read()
	if err != nil {
		return err
	}
	jobs, changed, err := fn(jobs)
	if err != nil || !changed {
		return err
	}
	sort.SliceStable(jobs, func(i, k int) bool { return jobs[i].At.Before(jobs[k].At) })
	data, err := json.MarshalIndent(jobs, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(b.Dir, File+".*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(b.Dir, File))
}

func (b Book) read() ([]Job, error) {
	data, err := os.ReadFile(filepath.Join(b.Dir, File))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var jobs []Job
	if err := json.Unmarshal(data, &jobs); err != nil {
		return nil, fmt.Errorf("read %s: %w", File, err)
	}
	sort.SliceStable(jobs, func(i, k int) bool { return jobs[i].At.Before(jobs[k].At) })
	return jobs, nil
}

func find(jobs []Job, id string) (int, error) {
	match := -1
	for i, j := range jobs {
		if j.ID == id {
			return i, nil
		}
		if id != "" && strings.HasPrefix(j.ID, id) {
			if match >= 0 {
				return -1, ErrAmbiguous
			}
			match = i
		}
	}
	if match < 0 {
		return -1, ErrNotFound
	}
	return match, nil
}

func newID() string {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%012x", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}
