package bot

import "github.com/superfive666/catan-island/backend/internal/game"

// Build costs in canonical order brick, lumber, wool, grain, ore (GAME-RULES §7).
var (
	costRoad       = game.Hand{1, 1, 0, 0, 0}
	costSettlement = game.Hand{1, 1, 1, 1, 0}
	costCity       = game.Hand{0, 0, 0, 2, 3}
	costDevCard    = game.Hand{0, 0, 1, 1, 1}
)

// discardAbove is the hand size a seven punishes (GAME-RULES §5).
const discardAbove = 7

// goal is a build the seat is saving for.
type goal struct {
	action game.ActionType
	cost   game.Hand
}

// goals lists the builds the seat can use now, best first: settlement, city, development card, then a road only
// while no settlement site is reachable. It depends on the board and pieces, never on the hand, so trades made
// towards a goal cannot undo each other.
func (t *table) goals() []goal {
	var out []goal
	pieces := t.me.PiecesLeft
	hasSpot := len(t.spots()) > 0
	if pieces.Settlements > 0 && hasSpot {
		out = append(out, goal{game.ActBuildSettlement, costSettlement})
	}
	if pieces.Cities > 0 && t.ownsSettlement() {
		out = append(out, goal{game.ActBuildCity, costCity})
	}
	if t.view.DevDeckSize > 0 {
		out = append(out, goal{game.ActBuyDevCard, costDevCard})
	}
	if t.wantRoad() {
		out = append(out, goal{game.ActBuildRoad, costRoad})
	}
	return out
}

func (t *table) ownsSettlement() bool {
	for v := range game.NumVertices {
		if t.owner[v] == t.seat && t.kind[v] == game.Settlement {
			return true
		}
	}
	return false
}

// wantRoad: a road is worth building only to reach a new settlement site, so only while none is reachable and a
// settlement piece is left to put there.
func (t *table) wantRoad() bool {
	p := t.me.PiecesLeft
	if p.Roads == 0 || p.Settlements == 0 || len(t.spots()) > 0 {
		return false
	}
	_, top, ok := best(t.roadEdges(), t.roadScore)
	return ok && top > 0
}

// missing is what h lacks to pay cost.
func missing(cost, h game.Hand) game.Hand {
	var out game.Hand
	for i := range cost {
		out[i] = max(0, cost[i]-h[i])
	}
	return out
}

// minDistance is the fewest cards h lacks for any goal, or -1 when there is no goal.
func minDistance(goals []goal, h game.Hand) int {
	d := -1
	for _, g := range goals {
		if n := missing(g.cost, h).Total(); d < 0 || n < d {
			d = n
		}
	}
	return d
}

// handScore is how much of each goal h already covers, earlier goals weighing more (a layered value in the spirit
// of research/03-catanatron.md §4.9).
func handScore(goals []goal, h game.Hand) int {
	score := 0
	for i, g := range goals {
		score += (len(goals) - i) * (g.cost.Total() - missing(g.cost, h).Total())
	}
	return score
}

// handOf converts wire counts to a Hand; unknown resources are ignored.
func handOf(c game.Counts) game.Hand {
	var h game.Hand
	for r, n := range c {
		if i := resIndex(r); i >= 0 {
			h[i] = n
		}
	}
	return h
}
