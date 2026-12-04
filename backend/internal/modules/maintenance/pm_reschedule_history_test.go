package maintenance

import (
	"context"
	"testing"
	"time"
)

func TestMemoryPMReschedulePreservesEveryChange(t *testing.T) {
	repo := newMemoryRepository()
	repo.pmSchedules["test-pm"] = PMSchedule{ID: "test-pm", PlannedDate: "2027-01-01", OriginalPlannedDate: "2027-01-01", Status: PMScheduled}
	when := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, change := range []struct{ date, reason, actor string }{
		{"2027-01-10", "Perubahan pertama", "user-1"},
		{"2027-02-01", "Perubahan kedua", "user-2"},
	} {
		if _, err := repo.ReschedulePMSchedule(context.Background(), "test-pm", change.date, change.reason, change.actor, when); err != nil {
			t.Fatal(err)
		}
		when = when.Add(time.Minute)
	}
	schedule, err := repo.GetPMSchedule(context.Background(), "test-pm")
	if err != nil || schedule == nil {
		t.Fatalf("schedule: %v", err)
	}
	h := schedule.RescheduleHistory
	if len(h) != 2 || h[0].OldPlannedDate != "2027-01-01" || h[0].NewPlannedDate != "2027-01-10" || h[1].OldPlannedDate != "2027-01-10" || h[1].NewPlannedDate != "2027-02-01" || h[1].Reason != "Perubahan kedua" || h[1].RescheduledBy != "user-2" {
		t.Fatalf("history: %+v", h)
	}
	// Callers cannot mutate the stored audit history through a returned slice.
	h[0].Reason = "changed"
	again, err := repo.GetPMSchedule(context.Background(), "test-pm")
	if err != nil || again.RescheduleHistory[0].Reason != "Perubahan pertama" {
		t.Fatal("history was changed outside the repository")
	}
}
