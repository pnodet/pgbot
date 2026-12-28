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
		if loc := regexp.MustCompile(`::xid8`).FindStringIndex(body); loc != nil {
			t.Errorf("%s: there is no xid to xid8 cast (42846); use age()", e.Name())
		}
	}
}
