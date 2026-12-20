package game

import (
	"fmt"
	"math"
	"strings"
)

type trajectory struct {
	Points []Coord
	Hits   []string
	Impact Coord
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

// trace evaluates and integrates entirely on the server. Team 1 uses a mirrored
// local x-axis, just like the original game, so both teams read left-to-right.
func (g *Game) traceLocked(shooter *Soldier, expression string, angle float64) (trajectory, error) {
	expr, err := ParseExpression(expression)
	if err != nil {
		return trajectory{}, err
	}
	if g.state.Mode == ModeFunction && (strings.Contains(strings.ToLower(expression), "y") || strings.Contains(strings.ToLower(expression), "v")) {
		return trajectory{}, fmt.Errorf("only x can be used in function mode")
	}
	if g.state.Mode == ModeODE1 && strings.Contains(strings.ToLower(expression), "v") {
		return trajectory{}, fmt.Errorf("v is only available in second-order mode")
	}
	if !finite(angle) || angle < -85 || angle > 85 {
		return trajectory{}, fmt.Errorf("angle must be between -85 and 85 degrees")
	}

	direction := 1.0
	if shooter.Team == 1 {
		direction = -1
	}
	x, y := shooter.X, shooter.Y
	v := math.Tan(angle * math.Pi / 180)
	if g.state.Mode != ModeODE2 {
		v = 0
	}
	// The projectile starts just outside the firing soldier.
	x += direction * 0.48
	if g.state.Mode == ModeFunction {
		y = expr.Eval(x, 0, 0) + shooter.Y - expr.Eval(shooter.X+direction*0.48, 0, 0)
	}
	if !finite(x) || !finite(y) {
		return trajectory{}, fmt.Errorf("function is undefined at the firing position")
	}

	points := []Coord{{shooter.X, shooter.Y}, {x, y}}
	hitSet := map[string]bool{}
	var hits []string
	impact := Coord{x, y}
	const step = 0.035
	const maxSteps = 6000

	for i := 0; i < maxSteps; i++ {
		oldX, oldY := x, y
		if g.state.Mode == ModeFunction {
			x += direction * step
			y = expr.Eval(x, 0, 0) + shooter.Y - expr.Eval(shooter.X+direction*0.48, 0, 0)
		} else if g.state.Mode == ModeODE1 {
			// Classical fourth-order Runge-Kutta integration of y'=f(x,y).
			k1 := expr.Eval(x, y, 0)
			k2 := expr.Eval(x+direction*step/2, y+direction*step*k1/2, 0)
			k3 := expr.Eval(x+direction*step/2, y+direction*step*k2/2, 0)
			k4 := expr.Eval(x+direction*step, y+direction*step*k3, 0)
			x += direction * step
			y += direction * step * (k1 + 2*k2 + 2*k3 + k4) / 6
		} else {
			// y''=f(x,y,v), integrated as a coupled first-order system.
			k1y, k1v := v, expr.Eval(x, y, v)
			k2y, k2v := v+direction*step*k1v/2, expr.Eval(x+direction*step/2, y+direction*step*k1y/2, v+direction*step*k1v/2)
			k3y, k3v := v+direction*step*k2v/2, expr.Eval(x+direction*step/2, y+direction*step*k2y/2, v+direction*step*k2v/2)
			k4y, k4v := v+direction*step*k3v, expr.Eval(x+direction*step, y+direction*step*k3y, v+direction*step*k3v)
			x += direction * step
			y += direction * step * (k1y + 2*k2y + 2*k3y + k4y) / 6
			v += direction * step * (k1v + 2*k2v + 2*k3v + k4v) / 6
		}
		if !finite(x) || !finite(y) || !finite(v) || math.Abs(y) > 10000 {
			impact = Coord{oldX, oldY}
			break
		}
		if math.Hypot(x-oldX, y-oldY) > 0.8 {
			impact = Coord{oldX, oldY}
			break
		}
		points = append(points, Coord{x, y})
		impact = Coord{x, y}

		for _, s := range g.state.Soldiers {
			if !s.Alive || s.ID == shooter.ID || hitSet[s.ID] {
				continue
			}
			if segmentDistance(s.X, s.Y, oldX, oldY, x, y) <= 0.48 {
				hitSet[s.ID] = true
				hits = append(hits, s.ID)
			}
		}
		if x < MinX || x > MaxX || y < MinY || y > MaxY || g.terrainCollision(x, y) {
			break
		}
	}
	if len(points) < 2 {
		return trajectory{}, fmt.Errorf("function cannot be fired from here")
	}
	return trajectory{Points: points, Hits: hits, Impact: impact}, nil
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
