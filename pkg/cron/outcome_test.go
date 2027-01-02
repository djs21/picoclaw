package cron

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCronService_SeparatesExecutionAndNotificationOutcome(t *testing.T) {
	t.Run("due run preserves ok when notification fails and advances schedule without retry", func(t *testing.T) {
		storePath := filepath.Join(t.TempDir(), "jobs.json")
		var runs int
		cs := NewCronService(storePath, nil)
		cs.SetOnJobOutcome(func(_ *CronJob) JobExecutionOutcome {
			runs++
			return JobExecutionOutcome{
				NotificationStatus: NotificationStatusError,
				NotificationErr:    errors.New("publish failed token=sk-secret1234567890"),
			}
		})

		everyMS := int64(60_000)
		job, err := cs.AddJob("NotifyFail", CronSchedule{Kind: "every", EveryMS: &everyMS}, "msg", "cli", "direct")
		if err != nil {
			t.Fatalf("AddJob: %v", err)
		}
		before := time.Now().UnixMilli()
		cs.executeJobByID(job.ID)

		if runs != 1 {
			t.Fatalf("runs = %d, want 1 (must not re-run on notification failure)", runs)
		}
		updated, ok := cs.GetJob(job.ID)
		if !ok {
			t.Fatal("job missing after due run")
		}
		if updated.State.LastStatus != "ok" || updated.State.LastError != "" {
			t.Fatalf("unexpected execution state: %+v", updated.State)
		}
		if updated.State.LastNotificationStatus != NotificationStatusError {
			t.Fatalf("LastNotificationStatus = %q, want %q", updated.State.LastNotificationStatus, NotificationStatusError)
		}
		if strings.Contains(updated.State.LastNotificationError, "sk-secret1234567890") ||
			!strings.Contains(updated.State.LastNotificationError, "[FILTERED]") {
			t.Fatalf("LastNotificationError not redacted: %q", updated.State.LastNotificationError)
		}
		if updated.State.NextRunAtMS == nil || *updated.State.NextRunAtMS < before+everyMS-1000 {
			t.Fatalf("expected NextRunAtMS advanced by interval, got %v", updated.State.NextRunAtMS)
		}
	})

	t.Run("queued and skipped notifications stay distinct from errors", func(t *testing.T) {
		storePath := filepath.Join(t.TempDir(), "jobs.json")
		cs := NewCronService(storePath, nil)

		everyMS := int64(60_000)
		job, err := cs.AddJob("NotifyStates", CronSchedule{Kind: "every", EveryMS: &everyMS}, "msg", "cli", "direct")
		if err != nil {
			t.Fatalf("AddJob: %v", err)
		}

		cs.SetOnJobOutcome(func(_ *CronJob) JobExecutionOutcome {
			return JobExecutionOutcome{NotificationStatus: NotificationStatusQueued}
		})
		cs.executeJobByID(job.ID)
		got, _ := cs.GetJob(job.ID)
		if got.State.LastStatus != "ok" || got.State.LastNotificationStatus != NotificationStatusQueued || got.State.LastNotificationError != "" {
			t.Fatalf("unexpected queued state: %+v", got.State)
		}

		cs.SetOnJobOutcome(func(_ *CronJob) JobExecutionOutcome {
			return JobExecutionOutcome{NotificationStatus: NotificationStatusSkipped}
		})
		cs.executeJobByID(job.ID)
		got, _ = cs.GetJob(job.ID)
		if got.State.LastStatus != "ok" || got.State.LastNotificationStatus != NotificationStatusSkipped || got.State.LastNotificationError != "" {
			t.Fatalf("unexpected skipped state: %+v", got.State)
		}
	})

	t.Run("execution error redacts secret and preserves notification outcome", func(t *testing.T) {
		storePath := filepath.Join(t.TempDir(), "jobs.json")
		cs := NewCronService(storePath, nil)
		cs.SetOnJobOutcome(func(_ *CronJob) JobExecutionOutcome {
			return JobExecutionOutcome{
				ExecutionErr:       errors.New("exec failed key=sk-secret1234567890"),
				NotificationStatus: NotificationStatusQueued,
			}
		})

		everyMS := int64(60_000)
		job, err := cs.AddJob("ExecFail", CronSchedule{Kind: "every", EveryMS: &everyMS}, "msg", "cli", "direct")
		if err != nil {
			t.Fatalf("AddJob: %v", err)
		}
		cs.executeJobByID(job.ID)

		got, _ := cs.GetJob(job.ID)
		if got.State.LastStatus != "error" {
			t.Fatalf("LastStatus = %q, want error", got.State.LastStatus)
		}
		if strings.Contains(got.State.LastError, "sk-secret1234567890") || !strings.Contains(got.State.LastError, "[FILTERED]") {
			t.Fatalf("LastError not redacted: %q", got.State.LastError)
		}
		if got.State.LastNotificationStatus != NotificationStatusQueued || got.State.LastNotificationError != "" {
			t.Fatalf("unexpected notification state: %+v", got.State)
		}
	})

	t.Run("one-shot jobs follow normal completion lifecycle despite notification error", func(t *testing.T) {
		storePath := filepath.Join(t.TempDir(), "jobs.json")
		cs := NewCronService(storePath, nil)
		var runs int
		cs.SetOnJobOutcome(func(_ *CronJob) JobExecutionOutcome {
			runs++
			return JobExecutionOutcome{
				NotificationStatus: NotificationStatusError,
				NotificationErr:    errors.New("bus closed"),
			}
		})

		at := time.Now().Add(time.Hour).UnixMilli()
		deleteJob, err := cs.AddJob("OnceDelete", CronSchedule{Kind: "at", AtMS: &at}, "msg", "cli", "direct")
		if err != nil {
			t.Fatalf("AddJob: %v", err)
		}
		cs.executeJobByID(deleteJob.ID)
		if _, ok := cs.GetJob(deleteJob.ID); ok {
			t.Fatal("one-shot DeleteAfterRun job should be removed despite notification failure")
		}

		keepJob, err := cs.AddJob("OnceKeep", CronSchedule{Kind: "at", AtMS: &at}, "msg", "cli", "direct")
		if err != nil {
			t.Fatalf("AddJob: %v", err)
		}
		keepJob.DeleteAfterRun = false
		if err := cs.UpdateJob(keepJob); err != nil {
			t.Fatalf("UpdateJob: %v", err)
		}
		cs.executeJobByID(keepJob.ID)
		updated, ok := cs.GetJob(keepJob.ID)
		if !ok {
			t.Fatal("non-deleted one-shot job missing")
		}
		if updated.Enabled || updated.State.NextRunAtMS != nil {
			t.Fatalf("one-shot job should be disabled with nil NextRunAtMS, got %+v", updated)
		}
		if updated.State.LastStatus != "ok" || updated.State.LastNotificationStatus != NotificationStatusError {
			t.Fatalf("unexpected state: %+v", updated.State)
		}
		if runs != 2 {
			t.Fatalf("runs = %d, want 2", runs)
		}
	})
}

func TestCronService_RunJobNowOutcome_PreservesScheduleAndRecordsState(t *testing.T) {
	storePath := filepath.Join(t.TempDir(), "jobs.json")
	cs := NewCronService(storePath, nil)

	everyMS := int64(3600_000)
	recurring, err := cs.AddJob("ManualRecurring", CronSchedule{Kind: "every", EveryMS: &everyMS}, "msg", "cli", "direct")
	if err != nil {
		t.Fatalf("AddJob: %v", err)
	}
	origNext := *recurring.State.NextRunAtMS

	cs.SetOnJobOutcome(func(_ *CronJob) JobExecutionOutcome {
		return JobExecutionOutcome{
			NotificationStatus: NotificationStatusError,
			NotificationErr:    errors.New("bus closed"),
		}
	})
	outcome, runErr := cs.RunJobNowOutcome(recurring.ID)
	if runErr != nil || outcome.ExecutionErr != nil || outcome.NotificationErr == nil {
		t.Fatalf("RunJobNowOutcome() = (%+v, %v), want nil execution err + notification err", outcome, runErr)
	}
	updated, ok := cs.GetJob(recurring.ID)
	if !ok {
		t.Fatal("job disappeared")
	}
	if updated.State.LastStatus != "ok" || updated.State.LastNotificationStatus != NotificationStatusError {
		t.Fatalf("unexpected state after manual run: %+v", updated.State)
	}
	if updated.State.NextRunAtMS == nil || *updated.State.NextRunAtMS != origNext {
		t.Fatalf("NextRunAtMS changed from %d to %v", origNext, updated.State.NextRunAtMS)
	}

	at := time.Now().Add(time.Hour).UnixMilli()
	oneShot, err := cs.AddJob("ManualOneShot", CronSchedule{Kind: "at", AtMS: &at}, "msg", "cli", "direct")
	if err != nil {
		t.Fatalf("AddJob: %v", err)
	}
	cs.SetOnJobOutcome(func(_ *CronJob) JobExecutionOutcome {
		return JobExecutionOutcome{ExecutionErr: errors.New("cmd failed")}
	})
	if err := cs.RunJobNow(oneShot.ID); err == nil {
		t.Fatal("expected RunJobNow to return execution failure")
	}
	afterFail, ok := cs.GetJob(oneShot.ID)
	if !ok || !afterFail.Enabled || afterFail.State.NextRunAtMS == nil || *afterFail.State.NextRunAtMS != at {
		t.Fatalf("manual RunJobNow altered one-shot schedule: %+v (ok=%v)", afterFail, ok)
	}
	if afterFail.State.LastStatus != "error" || !strings.Contains(afterFail.State.LastError, "cmd failed") {
		t.Fatalf("unexpected state after failed manual run: %+v", afterFail.State)
	}
}

func TestCronService_LegacyJobsJSONCompatibility(t *testing.T) {
	storePath := filepath.Join(t.TempDir(), "jobs.json")
	legacy := `{
  "version": 1,
  "jobs": [
    {
      "id": "legacy-ok",
      "name": "Legacy OK",
      "enabled": true,
      "schedule": {"kind": "every", "everyMs": 60000},
      "payload": {"kind": "agent_turn", "message": "ping", "channel": "cli", "to": "direct"},
      "state": {"lastRunAtMs": 1700000000000, "lastStatus": "ok"},
      "createdAtMs": 1700000000000,
      "updatedAtMs": 1700000000000
    }
  ]
}`
	if err := os.WriteFile(storePath, []byte(legacy), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	cs := NewCronService(storePath, nil)
	if err := cs.Load(); err != nil {
		t.Fatalf("Load: %v", err)
	}
	job, ok := cs.GetJob("legacy-ok")
	if !ok {
		t.Fatal("legacy job missing")
	}
	if job.State.LastStatus != "ok" || job.State.LastNotificationStatus != "" || job.State.LastNotificationError != "" {
		t.Fatalf("unexpected legacy job state: %+v", job.State)
	}

	job.Payload.Message = "ping-updated"
	if err := cs.UpdateJob(job); err != nil {
		t.Fatalf("UpdateJob: %v", err)
	}
	reloaded := NewCronService(storePath, nil)
	if err := reloaded.Load(); err != nil {
		t.Fatalf("reload Load: %v", err)
	}
	got, ok := reloaded.GetJob("legacy-ok")
	if !ok || got.State.LastStatus != "ok" || got.Payload.Message != "ping-updated" {
		t.Fatalf("unexpected reloaded legacy job: %+v", got)
	}
}
