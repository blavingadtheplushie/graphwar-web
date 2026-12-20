package game

import (
	"fmt"
	"math"
	"strings"
	"time"
)

func (g *Game) Join(name string) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.lastActive = time.Now()
	if g.state.Phase != "lobby" {
		return "", fmt.Errorf("this battle has already started")
	}
	if len(g.state.Players) >= 8 {
		return "", fmt.Errorf("room is full")
	}
	id := newID("p")
	g.addPlayerLocked(id, cleanName(name), false)
	g.addEventLocked(fmt.Sprintf("%s joined the room.", cleanName(name)))
	g.broadcast()
	return id, nil
}

func (g *Game) AddBot(playerID string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if playerID != g.state.HostID {
		return fmt.Errorf("only the host can add a bot")
	}
	if g.state.Phase != "lobby" {
		return fmt.Errorf("bots can only join in the lobby")
	}
	if len(g.state.Players) >= 8 {
		return fmt.Errorf("room is full")
	}
	g.addPlayerLocked(newID("p"), botNames[g.rng.Intn(len(botNames))], true)
	g.broadcast()
	return nil
}

func (g *Game) Start(playerID string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if playerID != g.state.HostID {
		return fmt.Errorf("only the host can start")
	}
	if g.state.Phase != "lobby" {
		return fmt.Errorf("battle already started")
	}
	if len(g.state.Players) < 2 {
		return fmt.Errorf("add at least one opponent")
	}
	g.startLocked()
	g.broadcast()
	return nil
}

func (g *Game) Restart(playerID string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if playerID != g.state.HostID {
		return fmt.Errorf("only the host can restart")
	}
	if g.state.Phase != "finished" {
		return fmt.Errorf("finish the battle before restarting")
	}
	g.state.Round++
	g.startLocked()
	g.broadcast()
	return nil
}

func (g *Game) Preview(playerID, expression string, angle float64) ([]Coord, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.lastActive = time.Now()
	if g.state.Phase != "playing" || g.state.Turn == nil || g.state.Turn.PlayerID != playerID {
		return nil, fmt.Errorf("wait for your turn")
	}
	shooter := g.soldierLocked(g.state.Turn.SoldierID)
	if shooter == nil || !shooter.Alive {
		return nil, fmt.Errorf("active soldier unavailable")
	}
	tr, err := g.traceLocked(shooter, expression, angle)
	if err != nil {
		return nil, err
	}
	return tr.Points, nil
}

func (g *Game) Fire(playerID, expression string, angle float64) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.lastActive = time.Now()
	if g.state.Phase != "playing" || g.state.Turn == nil || g.state.Turn.PlayerID != playerID {
		return fmt.Errorf("wait for your turn")
	}
	shooter := g.soldierLocked(g.state.Turn.SoldierID)
	if shooter == nil || !shooter.Alive {
		return fmt.Errorf("active soldier unavailable")
	}
	tr, err := g.traceLocked(shooter, expression, angle)
	if err != nil {
		return err
	}
	duration := int(math.Max(900, math.Min(6000, float64(len(tr.Points))*2.5)))
	g.state.Shot = &Shot{PlayerID: playerID, Expression: strings.TrimSpace(expression), Points: tr.Points, Hits: tr.Hits, Impact: tr.Impact, StartedUnixMS: time.Now().UnixMilli(), DurationMS: duration}
	g.state.Phase = "resolving"
	g.state.Turn.DeadlineUnixMS = 0
	g.resolveAt = time.Now().Add(time.Duration(duration)*time.Millisecond + 700*time.Millisecond)
	g.shotApplied = false
	g.addEventLocked(fmt.Sprintf("%s fired %s", g.playerLocked(playerID).Name, strings.TrimSpace(expression)))
	g.broadcast()
	return nil
}

func (g *Game) applyShotLocked() {
	if g.shotApplied || g.state.Shot == nil {
		return
	}
	g.shotApplied = true
	shot := g.state.Shot
	shooter := g.playerLocked(shot.PlayerID)
	for _, id := range shot.Hits {
		s := g.soldierLocked(id)
		if s == nil || !s.Alive {
			continue
		}
		s.Alive = false
		if p := g.playerLocked(s.PlayerID); p != nil {
			p.Alive--
			if shooter != nil && p.Team != shooter.Team {
				shooter.Kills++
			}
			g.addEventLocked(fmt.Sprintf("%s hit %s's soldier.", shooter.Name, p.Name))
		}
	}
	g.state.Craters = append(g.state.Craters, Point{X: shot.Impact[0], Y: shot.Impact[1], R: 0.8})
	g.state.Trails = append(g.state.Trails, Trail{PlayerID: shot.PlayerID, Points: shot.Points})
	if len(g.state.Trails) > 24 {
		g.state.Trails = g.state.Trails[len(g.state.Trails)-24:]
	}
}

func (g *Game) Tick() {
	g.mu.Lock()
	if g.state.Phase == "resolving" && !g.resolveAt.IsZero() && time.Now().After(g.resolveAt) {
		g.applyShotLocked()
		g.state.Phase = "playing"
		g.nextTurnLocked()
		g.broadcast()
	} else if g.state.Phase == "playing" && g.state.Turn != nil && g.state.Turn.DeadlineUnixMS > 0 && time.Now().UnixMilli() > g.state.Turn.DeadlineUnixMS {
		p := g.playerLocked(g.state.Turn.PlayerID)
		if p != nil {
			g.addEventLocked(fmt.Sprintf("%s ran out of time.", p.Name))
		}
		g.nextTurnLocked()
		g.broadcast()
	}
	g.mu.Unlock()
}

type candidate struct {
	expression string
	angle      float64
	score      float64
}

func (g *Game) botTurn(playerID string, generation uint64) {
	time.Sleep(1100 * time.Millisecond)
	g.mu.Lock()
	if g.state.Phase != "playing" || g.state.Turn == nil || g.state.Turn.PlayerID != playerID || generation != g.turnGeneration {
		g.mu.Unlock()
		return
	}
	shooter := g.soldierLocked(g.state.Turn.SoldierID)
	if shooter == nil {
		g.mu.Unlock()
		return
	}
	var enemies []*Soldier
	for _, s := range g.state.Soldiers {
		if s.Alive && s.Team != shooter.Team {
			enemies = append(enemies, s)
		}
	}
	if len(enemies) == 0 {
		g.mu.Unlock()
		return
	}
	var candidates []candidate
	if g.state.Mode == ModeODE2 {
		for _, a := range []float64{-55, -35, -15, 0, 15, 30, 45, 60} {
			for _, gravity := range []float64{0.08, 0.15, 0.25, 0.4} {
				candidates = append(candidates, candidate{expression: fmt.Sprintf("-%g", gravity), angle: a})
			}
		}
	} else {
		// Search quadratic arcs plus a few waves; scoring uses the exact game engine.
		for _, a := range []float64{-0.08, -0.04, -0.02, 0, 0.02, 0.04, 0.08} {
			for _, b := range []float64{-1.5, -0.75, 0, 0.75, 1.5} {
				expr := fmt.Sprintf("%g*(x-%g)^2+%g*(x-%g)", a, shooter.X, b, shooter.X)
				if g.state.Mode == ModeODE1 {
					// y'=a*(x-x0)+b produces a comparable family of arcs.
					expr = fmt.Sprintf("%g*(x-%g)+%g", 2*a, shooter.X, b)
				}
				candidates = append(candidates, candidate{expression: expr})
			}
		}
		candidates = append(candidates, candidate{expression: "sin((x-(" + fmt.Sprintf("%g", shooter.X) + "))/4)*3"})
	}
	bestScore := math.Inf(1)
	best := candidates[g.rng.Intn(len(candidates))]
	for _, c := range candidates {
		tr, err := g.traceLocked(shooter, c.expression, c.angle)
		if err != nil {
			continue
		}
		score := math.Inf(1)
		for _, enemy := range enemies {
			for _, pt := range tr.Points {
				d := math.Hypot(pt[0]-enemy.X, pt[1]-enemy.Y)
				if d < score {
					score = d
				}
			}
		}
		for _, hit := range tr.Hits {
			if s := g.soldierLocked(hit); s != nil {
				if s.Team == shooter.Team {
					score += 30
				} else {
					score -= 100
				}
			}
		}
		score += g.rng.Float64() * 0.35
		if score < bestScore {
			bestScore, best = score, c
		}
	}
	g.mu.Unlock()
	// A small imperfect offset keeps bots fun rather than deterministic snipers.
	if bestScore > 0.3 && g.rng.Float64() < 0.35 && g.state.Mode == ModeFunction {
		best.expression += "+0.15*sin(x)"
	}
	_ = g.Fire(playerID, best.expression, best.angle)
}
