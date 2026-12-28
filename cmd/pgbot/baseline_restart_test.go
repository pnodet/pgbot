package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pgrundev/pgbot/internal/model"
)

// The restart falls between the aged baseline and the last run, so comparing
// only with the last run would miss it and report boot queries as new.
func TestWithStore_restartBeforeLastRun(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	oldBoot, newBoot, reset := now.Add(-48*time.Hour), now.Add(-10*time.Minute), now.Add(-72*time.Hour)
	snap := func(at, boot time.Time, query int64) *model.Context {
		return &model.Context{
			SchemaVersion: model.SchemaVersion, Fingerprint: "restart", CollectedAt: at,
			Window:  model.Window{PostmasterStartAt: &boot, StatsResetAt: &reset},
			Queries: &model.Queries{Enabled: true, Top: []model.QueryStat{{QueryID: query, MeanMS: 10}}},
		}
	}
	path := filepath.Join(t.TempDir(), "baselines.db")
	withStore(path, snap(now.Add(-30*time.Minute), oldBoot, 1))
	withStore(path, snap(now.Add(-5*time.Minute), newBoot, 2))
	cur := snap(now, newBoot, 2)
	withStore(path, cur)

	if !strings.Contains(cur.DeltaSuppressedReason, "restarted") {
		t.Errorf("restart since the baseline went unnoticed: %q", cur.DeltaSuppressedReason)
	}
	if cur.Deltas == nil {
		t.Fatal("expected deltas against the aged baseline")
	}
	for _, d := range cur.Deltas.Changes {
		if strings.HasPrefix(d.ID, "query.") {
			t.Errorf("bogus query delta after a restart: %+v", d)
		}
	}
}
