package schedule

import (
	"errors"
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)

func TestClaimStartsEachDueJobOnce(t *testing.T) {
	b := Book{Dir: t.TempDir()}
	due, err := b.Add(Job{At: t0, Dir: "/tmp", Prompt: "measure"})
	if err != nil {
		t.Fatal(err)
	}
	later, _ := b.Add(Job{At: t0.Add(time.Hour), Dir: "/tmp", Prompt: "later"})

	got, err := b.Claim(t0)
	if err != nil || len(got) != 1 || got[0].ID != due.ID || got[0].State != Started {
		t.Fatalf("first claim = %+v, %v; want only %s, started", got, err, due.ID)
	}
	if again, _ := b.Claim(t0.Add(time.Minute)); len(again) != 0 {
		t.Fatalf("second claim started %d jobs again", len(again))
	}
	j, _ := b.Get(later.ID)
	if j.State != Pending {
		t.Fatalf("later job state = %s, want pending", j.State)
	}
}

func TestClaimDropsOldFinishedJobs(t *testing.T) {
	b := Book{Dir: t.TempDir()}
	j, _ := b.Add(Job{At: t0, Dir: "/tmp", Prompt: "old"})
	if _, err := b.Claim(t0); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Claim(t0.Add(Retention + time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Get(j.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("old started job still stored: %v", err)
	}
}

func TestAddRejectsBadJobs(t *testing.T) {
	b := Book{Dir: t.TempDir()}
	for name, j := range map[string]Job{
		"empty prompt":     {At: t0, Dir: "/tmp", Prompt: "  "},
		"relative dir":     {At: t0, Dir: "work", Prompt: "x"},
		"prompt too large": {At: t0, Dir: "/tmp", Prompt: string(make([]byte, MaxPrompt+1))},
	} {
		if _, err := b.Add(j); err == nil {
			t.Errorf("%s: Add accepted the job", name)
		}
	}
}

func TestRemoveByPrefix(t *testing.T) {
	b := Book{Dir: t.TempDir()}
	j, _ := b.Add(Job{At: t0, Dir: "/tmp", Prompt: "x"})
	if _, err := b.Remove(j.ID[:4]); err != nil {
		t.Fatal(err)
	}
	if jobs, _ := b.List(); len(jobs) != 0 {
		t.Fatalf("jobs after remove = %d", len(jobs))
	}
}
