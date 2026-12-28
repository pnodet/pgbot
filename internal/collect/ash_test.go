package collect

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pgrundev/pgbot/internal/conn"
)

func ws(typ, event string, qid int64) WaitSample {
	s := WaitSample{State: "active", BackendType: "client backend"}
	if typ != "" {
		s.WaitEventType = &typ
	}
	if event != "" {
		s.WaitEvent = &event
	}
	if qid != 0 {
		s.QueryID = &qid
	}
	return s
}

func TestBuildWaitProfile_bucketsAndCPU(t *testing.T) {
	var samples []WaitSample
	for i := 0; i < 44; i++ {
		samples = append(samples, ws("Lock", "transactionid", 1001))
	}
	for i := 0; i < 27; i++ {
		samples = append(samples, ws("", "", 1002)) // on CPU (nil type)
	}
	for i := 0; i < 21; i++ {
		samples = append(samples, ws("IO", "DataFileRead", 1002))
	}
	for i := 0; i < 8; i++ {
		samples = append(samples, ws("LWLock", "BufferMapping", 0))
	}
	wp := buildWaitProfile(samples, 5200*time.Millisecond, map[int64]string{1001: "UPDATE orders SET ..."})

	if wp.Samples != 100 {
		t.Fatalf("want 100 samples, got %d", wp.Samples)
	}
	if wp.Buckets[0].Type != "Lock" { // share-descending
		t.Errorf("top bucket should be Lock, got %s", wp.Buckets[0].Type)
	}
	get := func(typ string) float64 {
		for _, b := range wp.Buckets {
			if b.Type == typ {
				return b.Share
			}
		}
		return -1
	}
	if s := get("CPU"); s < 0.26 || s > 0.28 {
		t.Errorf("CPU synthetic bucket share want ~0.27, got %.3f", s)
	}
	if s := get("Lock"); s < 0.43 || s > 0.45 {
		t.Errorf("Lock share want ~0.44, got %.3f", s)
	}

	// Per-query attribution: query 1001 is entirely on locks.
	found := false
	for _, q := range wp.ByQuery {
		if q.QueryID == 1001 {
			found = true
			if q.LockShare < 0.99 {
				t.Errorf("query 1001 LockShare want 1.0, got %.3f", q.LockShare)
			}
			if q.SampleText == "" {
				t.Error("query 1001 should carry sample text")
			}
			if q.TopType != "Lock" {
				t.Errorf("query 1001 TopType want Lock, got %s", q.TopType)
			}
		}
	}
	if !found {
		t.Error("expected per-query attribution for query 1001")
	}
}

func TestBuildWaitProfile_empty(t *testing.T) {
	wp := buildWaitProfile(nil, 5*time.Second, nil)
	if !wp.Available || wp.Samples != 0 || len(wp.Buckets) != 0 {
		t.Errorf("empty profile should be available with 0 samples and no buckets, got %+v", wp)
	}
	if !wp.Thin() {
		t.Error("a 0-sample profile is thin")
	}
}

// T12 #7: a sampler whose every poll errored yields an UNAVAILABLE profile
// (not a misleading empty one), while the run itself completes normally.
func TestProfileFrom_failureVsIdle(t *testing.T) {
	// Broken sampler: all polls failed, no captured error (legacy path).
	broken := profileFrom(ashResult{attempts: 50, failures: 50}, nil)
	if broken.Available {
		t.Error("all-failed sampler must be marked unavailable")
	}
	if broken.Reason == "" {
		t.Error("unavailable profile should explain why")
	}
	// Same, but with the first poll error retained so the operator can see SQLSTATE.
	broken = profileFrom(ashResult{
		attempts: 50, failures: 50,
		firstErr: errors.New("ERROR: integer out of range (SQLSTATE 22003)"),
	}, nil)
	if !strings.Contains(broken.Reason, "integer out of range") {
		t.Errorf("captured poll error missing from Reason: %q", broken.Reason)
	}
	if !strings.Contains(broken.Reason, "22003") {
		t.Errorf("SQLSTATE missing from Reason: %q", broken.Reason)
	}
	// Idle DB: polls succeeded, just nothing active.
	idle := profileFrom(ashResult{attempts: 50, failures: 0}, nil)
	if !idle.Available || idle.Samples != 0 {
		t.Errorf("idle DB should be an available 0-sample profile, got %+v", idle)
	}
}

func TestAshSQL_versionGate(t *testing.T) {
	pg13 := ashSQL(conn.Capabilities{VersionNum: 130000})
	if !strings.Contains(pg13, "NULL::text") {
		t.Error("PG13 SQL must select a NULL text literal, not the query_id column")
	}
	pg14 := ashSQL(conn.Capabilities{VersionNum: 140000})
	if strings.Contains(pg14, "NULL::text") {
		t.Error("PG14+ SQL must select the real query_id column")
	}
	if strings.Contains(pg14, "query_id::text::bigint") || strings.Contains(pg14, "query_id::bigint") {
		t.Error("query_id must stay text — ::bigint overflows unsigned ids above 2^63-1")
	}
}

func TestWaitScanRow_unsignedQueryID(t *testing.T) {
	big := "18446744073709551615" // 2^64-1, does not fit int64
	s := waitScanRow{QueryID: &big}.sample()
	if s.QueryID != nil {
		t.Errorf("overflowing query_id must be dropped, got %d", *s.QueryID)
	}
	ok := "42"
	s = waitScanRow{QueryID: &ok}.sample()
	if s.QueryID == nil || *s.QueryID != 42 {
		t.Errorf("int64 query_id should parse, got %+v", s.QueryID)
	}
}

func TestFailPoll_stopsAfterIdenticalErrors(t *testing.T) {
	res := ashResult{}
	consecutive := 0
	var lastKey string
	stop := false
	err := &pgconn.PgError{Code: "22003"}
	for i := 0; i < 5; i++ {
		failPoll(&res, err, &consecutive, &lastKey, &stop)
		if stop {
			break
		}
	}
	if !stop {
		t.Fatal("identical errors must fail-fast")
	}
	if res.failures != ashFailFast {
		t.Errorf("should stop at %d failures, got %d", ashFailFast, res.failures)
	}
}

func TestFailPoll_timeoutsKeepSampling(t *testing.T) {
	res := ashResult{}
	consecutive, lastKey, stop := 0, "", false
	for i := 0; i < 10; i++ {
		failPoll(&res, context.DeadlineExceeded, &consecutive, &lastKey, &stop)
	}
	if stop || res.failures != 10 {
		t.Fatalf("timeouts must not end the window: stop=%v failures=%d", stop, res.failures)
	}
}
