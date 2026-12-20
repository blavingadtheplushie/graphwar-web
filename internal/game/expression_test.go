package game

import (
	"math"
	"testing"
	"time"
)

func TestExpressionEvaluation(t *testing.T) {
	tests := []struct {
		input   string
		x, want float64
	}{{"sin(x/4)*3", 2, 3 * math.Sin(.5)}, {"2x + 1", 3, 7}, {"-2^2", 0, -4}, {"2^-2", 0, .25}, {"sqrt(abs(x))", -9, 3}, {"1e-2 + pi", 0, .01 + math.Pi}}
	for _, tt := range tests {
		expr, err := ParseExpression(tt.input)
		if err != nil {
			t.Errorf("%s: %v", tt.input, err)
			continue
		}
		if got := expr.Eval(tt.x, 0, 0); math.Abs(got-tt.want) > 1e-9 {
			t.Errorf("%s: got %v want %v", tt.input, got, tt.want)
		}
	}
}
func TestInvalidExpressions(t *testing.T) {
	for _, input := range []string{"", "x+", "process.exit", "sqrt(x", "1..2", "unknown(x)"} {
		if _, err := ParseExpression(input); err == nil {
			t.Errorf("expected error for %q", input)
		}
	}
}
func TestClassicFunctionRejectsOtherVariables(t *testing.T) {
	g := &Game{state: State{Mode: "function"}}
	s := &Soldier{ID: "a", Team: 0, X: -10, Y: 2, Alive: true}
	g.state.Soldiers = []*Soldier{s}
	for _, expr := range []string{"y", "v", "dy"} {
		if _, err := g.traceLocked(s, expr); err == nil {
			t.Errorf("expected %s to be rejected", expr)
		}
	}
}
func TestDirectHitStopsTrajectory(t *testing.T) {
	g := &Game{state: State{Mode: "function", Terrain: []Point{}}}
	shooter := &Soldier{ID: "a", Team: 0, X: -10, Y: 2, Alive: true}
	enemy := &Soldier{ID: "b", Team: 1, X: 0, Y: 2, Alive: true}
	beyond := &Soldier{ID: "c", Team: 1, X: 5, Y: 2, Alive: true}
	g.state.Soldiers = []*Soldier{shooter, enemy, beyond}
	tr, err := g.traceLocked(shooter, "0")
	if err != nil {
		t.Fatal(err)
	}
	if len(tr.Hits) != 1 || tr.Hits[0] != "b" {
		t.Fatalf("expected only first direct hit, got %v", tr.Hits)
	}
	if tr.Impact[0] > 0 {
		t.Fatalf("shot continued through soldier: %v", tr.Impact)
	}
}
func TestTouchEliminatesImmediatelyWithoutTerrainDamage(t *testing.T) {
	g := &Game{state: State{Mode: "function", Terrain: []Point{{X: 5, Y: 5, R: 2}}, Players: []*Player{{ID: "pa", Team: 0, Alive: 2}, {ID: "pb", Team: 1, Alive: 2}}}}
	shooter := &Soldier{ID: "a", PlayerID: "pa", Team: 0, X: -10, Y: 2, Alive: true}
	enemy := &Soldier{ID: "b", PlayerID: "pb", Team: 1, X: 0, Y: 2, Alive: true}
	g.state.Soldiers = []*Soldier{shooter, enemy}
	g.state.Shot = &Shot{PlayerID: "pa", Hits: []string{"b"}, Points: []Coord{{-10, 2}, {0, 2}}}
	g.applyShotLocked()
	if enemy.Alive {
		t.Fatal("touched soldier is still alive")
	}
	if g.state.Players[1].Alive != 1 || g.state.Players[0].Kills != 1 {
		t.Fatal("wrong score or remaining soldiers")
	}
	if len(g.state.Terrain) != 1 || g.state.Terrain[0].R != 2 {
		t.Fatal("terrain was damaged")
	}
}
func TestHitTimingIsSynchronized(t *testing.T) {
	g := &Game{state: State{Mode: "function", Phase: "playing", Players: []*Player{{ID: "pa", Team: 0, Alive: 2}, {ID: "pb", Team: 1, Alive: 2}}}}
	shooter := &Soldier{ID: "a", PlayerID: "pa", Team: 0, X: -10, Y: 2, Alive: true}
	enemy := &Soldier{ID: "b", PlayerID: "pb", Team: 1, X: 0, Y: 2, Alive: true}
	g.state.Soldiers = []*Soldier{shooter, enemy}
	g.state.Turn = &Turn{PlayerID: "pa", SoldierID: "a"}
	if err := g.Fire("pa", "0"); err != nil {
		t.Fatal(err)
	}
	shot := g.state.Shot
	if len(shot.Hits) != 1 || shot.HitAtMS <= 0 || shot.SlowMoUntilMS <= time.Now().UnixMilli() {
		t.Fatalf("missing cinematic hit timing: %+v", shot)
	}
	if shot.HitIndex >= len(shot.Points) {
		t.Fatal("invalid hit index")
	}
}
