package game

import (
	"fmt"
	"math"
	"strings"
)

type trajectory struct {
	Points   []Coord
	Hits     []string
	Impact   Coord
	HitPoint Coord
	HitIndex int
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

// trace evaluates the classic y=f(x) shot on the server. The curve is translated
// through the firing soldier and mirrored for the right-hand team, as in Graphwar.
func (g *Game) traceLocked(shooter *Soldier, expression string) (trajectory, error) {
	expr, err := ParseExpression(expression)
	if err != nil {
		return trajectory{}, err
	}
	lower := strings.ToLower(expression)
	if strings.Contains(lower, "y") || strings.Contains(lower, "v") {
		return trajectory{}, fmt.Errorf("only x can be used")
	}
	direction := 1.0
	if shooter.Team == 1 {
		direction = -1
	}
	startX := shooter.X + direction*SoldierRadius
	offset := shooter.Y - expr.Eval(startX, 0, 0)
	if !finite(offset) {
		return trajectory{}, fmt.Errorf("function is undefined at the firing position")
	}
	x, y := startX, expr.Eval(startX, 0, 0)+offset
	points := []Coord{{shooter.X, shooter.Y}, {x, y}}
	impact := Coord{x, y}
	const step = 0.025
	const maxSteps = 10000
	for i := 0; i < maxSteps; i++ {
		oldX, oldY := x, y
		x += direction * step
		y = expr.Eval(x, 0, 0) + offset
		if !finite(x) || !finite(y) || math.Abs(y) > 10000 || math.Hypot(x-oldX, y-oldY) > 0.8 {
			impact = Coord{oldX, oldY}
			break
		}
		points = append(points, Coord{x, y})
		impact = Coord{x, y}
		for _, s := range g.state.Soldiers {
			if !s.Alive || s.ID == shooter.ID {
				continue
			}
			if segmentDistance(s.X, s.Y, oldX, oldY, x, y) <= SoldierRadius {
				return trajectory{Points: points, Hits: []string{s.ID}, Impact: impact, HitPoint: impact, HitIndex: len(points) - 1}, nil
			}
		}
		if x < MinX || x > MaxX || y < MinY || y > MaxY || g.terrainCollision(x, y) {
			break
		}
	}
	if len(points) < 2 {
		return trajectory{}, fmt.Errorf("function cannot be fired from here")
	}
	return trajectory{Points: points, Impact: impact, HitIndex: -1}, nil
}
func segmentDistance(px, py, ax, ay, bx, by float64) float64 {
	dx, dy := bx-ax, by-ay
	if dx == 0 && dy == 0 {
		return math.Hypot(px-ax, py-ay)
	}
	t := ((px-ax)*dx + (py-ay)*dy) / (dx*dx + dy*dy)
	t = math.Max(0, math.Min(1, t))
	return math.Hypot(px-(ax+t*dx), py-(ay+t*dy))
}
