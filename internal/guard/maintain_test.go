package guard_test

import (
	"testing"

	"github.com/squitoey/atlas/internal/guard"
)

func TestTheMaintainSweepRunsAlongsideAProductionListBecauseItNamesNoHostAndOnlyReads(t *testing.T) {
	for _, command := range []string{
		`atlas maintain sweep`,
		`atlas maintain sweep --since 48h --out findings.json`,
	} {
		if got := guard.Check(command, "", production); got.Deny {
			t.Errorf("%q: denied by %s, want allowed", command, got.Rule)
		}
	}
}
