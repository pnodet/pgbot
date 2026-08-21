package providers

import (
	"strings"
	"testing"
)

func TestRemediateGUC(t *testing.T) {
	neon := For("neon").SettingsLayer
	got := RemediateGUC(neon, "neondb", "random_page_cost", "1.1")
	if got != `ALTER DATABASE "neondb" SET random_page_cost = 1.1;` {
		t.Errorf("got %q", got)
	}
	generic := Generic().SettingsLayer
	got = RemediateGUC(generic, "db", "work_mem", "'16MB'")
	if got != "ALTER SYSTEM SET work_mem = '16MB'; SELECT pg_reload_conf();" {
		t.Errorf("generic ALTER SYSTEM, got %q", got)
	}
}

func TestRewriteGUCRemediation(t *testing.T) {
	layer := For("neon").SettingsLayer
	in := "Set track_io_timing = on (a reload, no restart)."
	out := RewriteGUCRemediation(layer, "neondb", in)
	if !strings.Contains(out, `ALTER DATABASE "neondb"`) {
		t.Errorf("should append ALTER DATABASE note, got %q", out)
	}
}
