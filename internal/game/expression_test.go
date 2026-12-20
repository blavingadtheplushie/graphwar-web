package game

import (
	"math"
	"testing"
)

func TestExpressionEvaluation(t *testing.T) {
	tests := []struct {
		input         string
		x, y, v, want float64
	}{
		{"sin(x/4)*3", 2, 0, 0, 3 * math.Sin(.5)},
		{"2x + 1", 3, 0, 0, 7},
		{"-2^2", 0, 0, 0, -4},
		{"2^-2", 0, 0, 0, .25},
		{"sqrt(abs(x))", -9, 0, 0, 3},
		{"max(x,y)+v", 2, 4, 3, 7},
		{"1e-2 + pi", 0, 0, 0, .01 + math.Pi},
	}
	for _, tt := range tests {
		expr, err := ParseExpression(tt.input)
		if err != nil {
			t.Errorf("%s: %v", tt.input, err)
			continue
		}
		if got := expr.Eval(tt.x, tt.y, tt.v); math.Abs(got-tt.want) > 1e-9 {
			t.Errorf("%s: got %v want %v", tt.input, got, tt.want)
		}
	}
}

func TestInvalidExpressions(t *testing.T) {
	for _, input := range []string{"", "2+", "sin x", "wat(x)", "1/0+)", "((((x)", "x;panic"} {
		if _, err := ParseExpression(input); err == nil {
			t.Errorf("expected error for %q", input)
		}
	}
}

func TestTrajectoryModesAndCollision(t *testing.T) {
	for _, mode := range []Mode{ModeFunction, ModeODE1, ModeODE2} {
		g := &Game{state: State{Mode: mode, Terrain: []Point{}}}
		shooter := &Soldier{ID: "a", Team: 0, X: -15, Y: 2, Alive: true}
		enemy := &Soldier{ID: "b", Team: 1, X: 15, Y: 2, Alive: true}
		g.state.Soldiers = []*Soldier{shooter, enemy}
		expression := "0"
		if mode == ModeFunction {
			expression = "sin(x/4)*3"
		}
		tr, err := g.traceLocked(shooter, expression, 0)
		if err != nil {
			t.Fatalf("%s: %v", mode, err)
		}
		if len(tr.Points) < 10 {
			t.Fatalf("%s: only %d points", mode, len(tr.Points))
		}
		for _, p := range tr.Points {
			if !finite(p[0]) || !finite(p[1]) {
				t.Fatalf("%s: non-finite point", mode)
			}
		}
	}
}

func TestDirectHit(t *testing.T) {
	g := &Game{state: State{Mode: ModeFunction, Terrain: []Point{}}}
	shooter := &Soldier{ID: "a", Team: 0, X: -10, Y: 2, Alive: true}
	enemy := &Soldier{ID: "b", Team: 1, X: 0, Y: 2, Alive: true}
	g.state.Soldiers = []*Soldier{shooter, enemy}
	tr, err := g.traceLocked(shooter, "0", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(tr.Hits) != 1 || tr.Hits[0] != "b" {
		t.Fatalf("expected direct hit, got %v", tr.Hits)
	}
}
