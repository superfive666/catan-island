package e2e

// docs/ADMIN-DESIGN.md §12.5 case E-28, part 2. This file name sorts after fullgame_test.go so it runs after
// TestFullGameHumansAndBots (part 1, the baseline, is in admin_reports_test.go). The crash test may have restarted
// the server in between, which drops admin sessions: adminCall re-logs in.
//
//	TestAdminCaseE28ReportsAfterFullGame   E-28

import (
	"os"
	"testing"
)

// TestAdminCaseE28ReportsAfterFullGame — E-28 (CATAN_E2E_FULL=1 only): the games report's finished outcomes grew
// by at least one, and the wins report's winner kinds add up to its finished games.
func TestAdminCaseE28ReportsAfterFullGame(t *testing.T) {
	if os.Getenv("CATAN_E2E_FULL") != "1" {
		t.Skip("E-28 runs with CATAN_E2E_FULL=1")
	}
	adminToken(t)
	if e28FinishedBaseline < 0 {
		t.Fatal("no baseline: TestAdminCaseE28Baseline did not run (run the whole package, not -run on this test)")
	}
	var g gamesReport
	adminGet(t, "/analytics/games?"+freshRange(), &g)
	if g.Outcomes.Finished < e28FinishedBaseline+1 {
		t.Fatalf("finished games %d -> %d around the full game", e28FinishedBaseline, g.Outcomes.Finished)
	}
	var w winsReport
	adminGet(t, "/analytics/wins?"+freshRange(), &w)
	if w.WinnerKind.Human+w.WinnerKind.Bot != w.FinishedGames || w.FinishedGames < 1 {
		t.Fatalf("wins: human %d + bot %d != finished %d", w.WinnerKind.Human, w.WinnerKind.Bot, w.FinishedGames)
	}
	if w.FinishedGames != g.Outcomes.Finished && exactCounts() {
		t.Errorf("wins finished_games %d != games outcomes.finished %d", w.FinishedGames, g.Outcomes.Finished)
	}
}
