package collect

import (
	"context"
	"net/url"
	"os"
	"testing"

	"github.com/pgrundev/pgbot/internal/conn"
)

// Stock Postgres accepts neon.* as placeholder settings, so the SQL and its unit
// handling can be checked without a Neon compute.
func TestIntegration_neonSQL(t *testing.T) {
	d := os.Getenv("PGBOT_TEST_DSN")
	if d == "" {
		t.Skip("set PGBOT_TEST_DSN to run integration tests")
	}
	for setting, want := range map[string]int64{"16TB": 16 << 40, "-1": -1, "": 0} {
		u, err := url.Parse(d)
		if err != nil {
			t.Fatal(err)
		}
		if setting != "" {
			q := u.Query()
			q.Set("options", "-c neon.max_cluster_size="+setting)
			u.RawQuery = q.Encode()
		}
		ctx := context.Background()
		target, err := conn.Connect(ctx, u.String())
		if err != nil {
			t.Fatal(err)
		}
		row, err := queryOne[neonRow](ctx, target, sqlNeon)
		target.Close()
		if err != nil {
			t.Fatalf("%q: %v", setting, err)
		}
		if row.MaxCluster != want || row.Size <= 0 {
			t.Errorf("%q: got limit %d (want %d), size %d", setting, row.MaxCluster, want, row.Size)
		}
	}
}

func TestLFCRatio(t *testing.T) {
	n := func(v int64) *int64 { return &v }
	if r := (lfcRow{Hits: n(1000)}).ratio(); r != nil {
		t.Errorf("no miss counter must mean unknown, got %v", *r)
	}
	if r := (lfcRow{Hits: n(0), Misses: n(0)}).ratio(); r != nil {
		t.Errorf("no traffic must mean unknown, got %v", *r)
	}
	if r := (lfcRow{Hits: n(75), Misses: n(25)}).ratio(); r == nil || *r != 0.75 {
		t.Errorf("want 0.75, got %v", r)
	}
}
