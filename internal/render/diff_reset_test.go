package render

import (
	"strings"
	"testing"

	"github.com/pgrundev/pgbot/internal/model"
)

func TestDiffReport_resetWording(t *testing.T) {
	render := func(in DiffInput) string {
		var b strings.Builder
		DiffReport(&b, in)
		return b.String()
	}
	if out := render(DiffInput{ResetReason: "statistics reset 3m ago", Deltas: &model.Deltas{}}); strings.Contains(out, "nothing material changed") {
		t.Errorf("a reset must not read as a clean diff:\n%s", out)
	}
	out := render(DiffInput{QueryReason: "server restarted 3m ago", Deltas: &model.Deltas{Changes: []model.Delta{{ID: "table.seq_scans", Subject: "public.t"}}}})
	if strings.Contains(out, "meaningless") || strings.Contains(out, "statistics were reset") || !strings.Contains(out, "public.t") {
		t.Errorf("a query-only restart must keep table changes credible:\n%s", out)
	}
}
