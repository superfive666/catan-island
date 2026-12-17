package room

import (
	"crypto/rand"
	"fmt"
	"math/big"

	"github.com/superfive666/catan-island/backend/internal/game"
)

// Every random input of a game is drawn here, from crypto/rand only, and handed to the engine as data (GAME-RULES
// §13, SECURITY.md §3): turn order, island layout, deck order, dice and steal index.

// randN returns a uniform int in [0, n). crypto/rand does not fail on supported platforms (Go 1.24+ crashes the
// program instead), so an error here is unreachable.
func randN(n int) int {
	v, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		panic(fmt.Sprintf("crypto/rand: %v", err))
	}
	return int(v.Int64())
}

// shuffle is a Fisher-Yates shuffle over crypto/rand.
func shuffle[T any](xs []T) {
	for i := len(xs) - 1; i > 0; i-- {
		j := randN(i + 1)
		xs[i], xs[j] = xs[j], xs[i]
	}
}

// Official compositions (GAME-RULES §2.2, §8).
var (
	terrainSet = []game.Terrain{game.Forest, game.Forest, game.Forest, game.Forest, game.Pasture, game.Pasture,
		game.Pasture, game.Pasture, game.Fields, game.Fields, game.Fields, game.Fields, game.Hills, game.Hills,
		game.Hills, game.Mountains, game.Mountains, game.Mountains, game.Desert}
	tokenSet = []int{2, 3, 3, 4, 4, 5, 5, 6, 6, 8, 8, 9, 9, 10, 10, 11, 11, 12}
	portSet  = []game.PortType{game.GenericPort, game.GenericPort, game.GenericPort, game.GenericPort, "brick",
		"lumber", "wool", "grain", "ore"}
	deckSet = func() []game.DevCard {
		var d []game.DevCard
		for _, c := range []struct {
			card game.DevCard
			n    int
		}{{game.Knight, 14}, {game.VictoryPoint, 5}, {game.RoadBuilding, 2}, {game.Invention, 2},
			{game.MonopolyCard, 2}} {
			for range c.n {
				d = append(d, c.card)
			}
		}
		return d
	}()
)

// maxLayoutDraws bounds the red-rule rejection sampling. A valid token placement exists for every terrain shuffle
// and roughly a third of uniform placements pass, so hitting the bound means a broken generator, not bad luck.
const maxLayoutDraws = 10000

// newInit draws everything NewGame takes for a room of players seats (ARCHITECTURE §7 start): the turn order, the
// island layout (terrain shuffle, then token shuffles re-drawn until the red rule holds, then an independent port
// shuffle) and the 25-card deck order.
func newInit(players, maxRounds int) (game.Init, error) {
	in := game.Init{Config: game.Config{Players: players, MaxRounds: maxRounds}}
	for seat := range players {
		in.TurnOrder = append(in.TurnOrder, seat)
	}
	shuffle(in.TurnOrder)
	terrain := append([]game.Terrain(nil), terrainSet...)
	shuffle(terrain)
	copy(in.Layout.Terrain[:], terrain)
	ports := append([]game.PortType(nil), portSet...)
	shuffle(ports)
	copy(in.Layout.Port[:], ports)
	in.DevDeck = append([]game.DevCard(nil), deckSet...)
	shuffle(in.DevDeck)
	for range maxLayoutDraws {
		tokens := append([]int(nil), tokenSet...)
		shuffle(tokens)
		k := 0
		for h := range game.NumHexes {
			in.Layout.Token[h] = 0
			if in.Layout.Terrain[h] != game.Desert {
				in.Layout.Token[h], k = tokens[k], k+1
			}
		}
		_, err := game.NewGame(in.Config, in.TurnOrder, in.Layout, in.DevDeck)
		if err == nil {
			return in, nil
		}
		if game.ErrorCode(err) != game.CodeInvalidLayout {
			return game.Init{}, fmt.Errorf("new game: %w", err)
		}
	}
	return game.Init{}, fmt.Errorf("no valid token layout in %d draws", maxLayoutDraws)
}

// fillRandom sets the server-drawn fields of a: the dice of a roll, and the steal index of a robber move, uniform
// over the victim's hand size in the current state (0 when there is nothing to steal). Anything a client might
// have put there is overwritten.
func fillRandom(s game.State, a *game.Action) {
	a.Dice, a.StealIndex = [2]int{}, 0
	switch a.Type {
	case game.ActRoll:
		a.Dice = [2]int{1 + randN(6), 1 + randN(6)}
	case game.ActMoveRobber:
		if a.Victim >= 0 && a.Victim < len(s.Players) {
			if k := s.Players[a.Victim].Hand.Total(); k > 0 {
				a.StealIndex = randN(k)
			}
		}
	}
}
