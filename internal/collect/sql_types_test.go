package collect

import (
	"regexp"
	"strings"
	"testing"
)

// int4CastRe matches an explicit narrowing to int4: ::int, ::int4, ::integer.
// ::int2 (catalog keys), ::int8, ::int[], and ::interval are allowed.
var int4CastRe = regexp.MustCompile(`::int(?:4|eger)?(?:\s|$|,|\)|;)`)

func TestSQL_noInt4Casts(t *testing.T) {
	entries, err := allEmbeddedSQL.ReadDir("sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		b, err := allEmbeddedSQL.ReadFile("sql/" + e.Name())
		if err != nil {
			t.Fatal(err)
		}
		body := stripSQLComments(string(b))
		if loc := int4CastRe.FindStringIndex(body); loc != nil {
			t.Errorf("%s: int4-narrowing cast %q — use ::bigint", e.Name(), strings.TrimSpace(body[loc[0]:min(len(body), loc[1]+16)]))
		}
		if loc := regexp.MustCompile(`\bage\s*\(`).FindStringIndex(body); loc != nil {
			t.Errorf("%s: age() returns int4 and overflows on Neon; use xid8 subtraction", e.Name())
		}
	}
}

func TestSQL_mxidAgeWidened(t *testing.T) {
	b, err := allEmbeddedSQL.ReadFile("sql/limits.sql")
	if err != nil {
		t.Fatal(err)
	}
	body := stripSQLComments(string(b))
	if !regexp.MustCompile(`mxid_age\s*\(`).MatchString(body) {
		t.Fatal("limits.sql: expected mxid_age() (MultiXactId has no xid8 equivalent)")
	}
	if !regexp.MustCompile(`mxid_age\s*\([^)]+\)::bigint`).MatchString(body) {
		t.Error("limits.sql: mxid_age() must be widened to ::bigint immediately")
	}
}

func TestSQL_xid8AgeHelper(t *testing.T) {
	for _, f := range []string{"sql/limits.sql", "sql/horizon.sql"} {
		b, err := allEmbeddedSQL.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), "pg_current_xact_id()") {
			t.Errorf("%s: xid age must use pg_current_xact_id() xid8 subtraction", f)
		}
	}
}
