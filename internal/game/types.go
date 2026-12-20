package game

import (
	"fmt"
	"math"
	"math/rand"
	"strings"
	"sync"
	"time"
)

const (
	MinX, MaxX    = -25.0, 25.0
	MinY, MaxY    = -14.61, 14.61
	TurnDuration  = 60 * time.Second
	SoldierRadius = 0.455
)

type Point struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	R float64 `json:"r"`
}
type Coord [2]float64

type Player struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Team        int    `json:"team"`
	Color       string `json:"color"`
	Bot         bool   `json:"bot"`
	Kills       int    `json:"kills"`
	Alive       int    `json:"alive"`
	Connected   bool   `json:"connected"`
	nextSoldier int
}
type Soldier struct {
	ID       string  `json:"id"`
	PlayerID string  `json:"player_id"`
	Team     int     `json:"team"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	Alive    bool    `json:"alive"`
	Formula  string  `json:"formula"`
}
type Turn struct {
	PlayerID       string `json:"player_id"`
	SoldierID      string `json:"soldier_id"`
	DeadlineUnixMS int64  `json:"deadline_unix_ms"`
}
type Shot struct {
	PlayerID      string   `json:"player_id"`
	Expression    string   `json:"expression"`
	Points        []Coord  `json:"points"`
	Hits          []string `json:"hits"`
	Impact        Coord    `json:"impact"`
	StartedUnixMS int64    `json:"started_unix_ms"`
	DurationMS    int      `json:"duration_ms"`
	HitAtMS       int      `json:"hit_at_ms"`
	HitPoint      Coord    `json:"hit_point"`
	SlowMoUntilMS int64    `json:"slowmo_until_ms"`
	HitIndex      int      `json:"hit_index"`
}
type Trail struct {
	PlayerID string  `json:"player_id"`
	Points   []Coord `json:"points"`
}
type Event struct {
	ID       int    `json:"id"`
	Text     string `json:"text"`
	AtUnixMS int64  `json:"at_unix_ms"`
}
type State struct {
	ID         string     `json:"id"`
	Code       string     `json:"code"`
	Phase      string     `json:"phase"`
	Mode       string     `json:"mode"`
	Round      int        `json:"round"`
	YouID      string     `json:"you_id,omitempty"`
	Players    []*Player  `json:"players"`
	Soldiers   []*Soldier `json:"soldiers"`
	Terrain    []Point    `json:"terrain"`
	Turn       *Turn      `json:"turn"`
	Shot       *Shot      `json:"shot"`
	Trails     []Trail    `json:"trails"`
	Events     []Event    `json:"events"`
	WinnerTeam int        `json:"winner_team"`
	HostID     string     `json:"host_id"`
}
type Game struct {
	mu             sync.Mutex
	state          State
	rng            *rand.Rand
	hub            *Hub
	turnIndex      int
	turnGeneration uint64
	resolveAt      time.Time
	shotApplied    bool
	createdAt      time.Time
	lastActive     time.Time
}

func cleanName(name string) string {
	name = strings.Join(strings.Fields(strings.TrimSpace(name)), " ")
	if name == "" {
		return "Anonymous"
	}
	r := []rune(name)
	if len(r) > 20 {
		name = string(r[:20])
	}
	return name
}
func newGame(id, code, name string, private bool, hub *Hub) (*Game, string, error) {
	g := &Game{rng: rand.New(rand.NewSource(time.Now().UnixNano())), hub: hub, createdAt: time.Now(), lastActive: time.Now()}
	g.state = State{ID: id, Code: code, Phase: "lobby", Mode: "function", Round: 1, WinnerTeam: -1, Terrain: []Point{}, Trails: []Trail{}, Events: []Event{}}
	pid := newID("p")
	g.state.HostID = pid
	g.addPlayerLocked(pid, cleanName(name), false)
	if !private {
		for i := 0; i < 3; i++ {
			g.addPlayerLocked(newID("p"), botNames[i], true)
		}
		g.startLocked()
	}
	return g, pid, nil
}

var botNames = []string{"Wolfram", "Deep Thought", "Ada", "Hypatia", "Noether", "Turing"}
var teamColors = []string{"#ef5548", "#20b8c7"}

func (g *Game) addPlayerLocked(id, name string, bot bool) {
	team := len(g.state.Players) % 2
	g.state.Players = append(g.state.Players, &Player{ID: id, Name: name, Team: team, Color: teamColors[team], Bot: bot, Connected: true})
}
func (g *Game) addEventLocked(text string) {
	id := 1
	if len(g.state.Events) > 0 {
		id = g.state.Events[len(g.state.Events)-1].ID + 1
	}
	g.state.Events = append(g.state.Events, Event{ID: id, Text: text, AtUnixMS: time.Now().UnixMilli()})
	if len(g.state.Events) > 30 {
		g.state.Events = g.state.Events[len(g.state.Events)-30:]
	}
}
func (g *Game) generateTerrainLocked() {
	g.state.Terrain = nil
	// Original Graphwar: 15 ± 7 black circles, radius 40 ± 25 pixels on a 770px plane.
	n := int(math.Round(g.rng.NormFloat64()*7 + 15))
	if n < 5 {
		n = 5
	}
	if n > 30 {
		n = 30
	}
	for i := 0; i < n; i++ {
		r := g.rng.NormFloat64()*25 + 40
		if r < 12 {
			r = 12
		}
		if r > 100 {
			r = 100
		}
		g.state.Terrain = append(g.state.Terrain, Point{X: g.rng.Float64()*50 - 25, Y: (g.rng.Float64() - .5) * 29.22, R: r * 50 / 770})
	}
}
func (g *Game) spawnSoldiersLocked() {
	g.state.Soldiers = nil
	for pi, p := range g.state.Players {
		p.Alive = 2
		p.nextSoldier = 0
		for s := 0; s < 2; s++ {
			var x, y float64
			for attempt := 0; attempt < 300; attempt++ {
				x = 1 + g.rng.Float64()*23
				if p.Team == 0 {
					x = -x
				}
				y = -13.5 + g.rng.Float64()*27
				if g.positionFree(x, y, 1.3) {
					break
				}
			}
			g.state.Soldiers = append(g.state.Soldiers, &Soldier{ID: fmt.Sprintf("s-%d-%d", pi, s), PlayerID: p.ID, Team: p.Team, X: x, Y: y, Alive: true, Formula: "sin(x/4)*3"})
		}
	}
}
func (g *Game) positionFree(x, y, radius float64) bool {
	if x-radius < MinX || x+radius > MaxX || y-radius < MinY || y+radius > MaxY || g.terrainCollision(x, y) {
		return false
	}
	for _, s := range g.state.Soldiers {
		if math.Hypot(s.X-x, s.Y-y) < radius+1.3 {
			return false
		}
	}
	return true
}
func (g *Game) terrainCollision(x, y float64) bool {
	for _, c := range g.state.Terrain {
		if math.Hypot(x-c.X, y-c.Y) <= c.R {
			return true
		}
	}
	return false
}
func (g *Game) startLocked() {
	g.state.Phase = "playing"
	g.state.WinnerTeam = -1
	g.state.Shot = nil
	g.state.Trails = nil
	g.turnIndex = -1
	g.generateTerrainLocked()
	g.spawnSoldiersLocked()
	g.addEventLocked("Battle started.")
	g.nextTurnLocked()
}
func (g *Game) nextTurnLocked() {
	if g.checkWinnerLocked() {
		return
	}
	g.state.Shot = nil
	g.shotApplied = false
	for i := 0; i < len(g.state.Players); i++ {
		g.turnIndex = (g.turnIndex + 1) % len(g.state.Players)
		p := g.state.Players[g.turnIndex]
		if p.Alive == 0 {
			continue
		}
		var soldier *Soldier
		for j := 0; j < 2; j++ {
			idx := (p.nextSoldier + j) % 2
			s := g.state.Soldiers[g.turnIndex*2+idx]
			if s.Alive {
				soldier = s
				p.nextSoldier = (idx + 1) % 2
				break
			}
		}
		if soldier == nil {
			continue
		}
		g.state.Turn = &Turn{PlayerID: p.ID, SoldierID: soldier.ID, DeadlineUnixMS: time.Now().Add(TurnDuration).UnixMilli()}
		g.turnGeneration++
		g.addEventLocked(fmt.Sprintf("%s's turn.", p.Name))
		if p.Bot {
			go g.botTurn(p.ID, g.turnGeneration)
		}
		return
	}
}
func (g *Game) checkWinnerLocked() bool {
	aliveTeams := map[int]bool{}
	for _, p := range g.state.Players {
		if p.Alive > 0 {
			aliveTeams[p.Team] = true
		}
	}
	if len(aliveTeams) > 1 {
		return false
	}
	g.state.Phase = "finished"
	g.state.Turn = nil
	g.state.Shot = nil
	g.state.WinnerTeam = -1
	for team := range aliveTeams {
		g.state.WinnerTeam = team
	}
	g.addEventLocked("Battle finished.")
	return true
}
func (g *Game) playerLocked(id string) *Player {
	for _, p := range g.state.Players {
		if p.ID == id {
			return p
		}
	}
	return nil
}
func (g *Game) soldierLocked(id string) *Soldier {
	for _, s := range g.state.Soldiers {
		if s.ID == id {
			return s
		}
	}
	return nil
}
func (g *Game) Snapshot(youID string) State {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.snapshotLocked(youID)
}
func (g *Game) snapshotLocked(youID string) State {
	s := g.state
	s.YouID = youID
	s.Players = append([]*Player(nil), g.state.Players...)
	s.Soldiers = append([]*Soldier(nil), g.state.Soldiers...)
	s.Terrain = append([]Point(nil), g.state.Terrain...)
	s.Trails = append([]Trail(nil), g.state.Trails...)
	s.Events = append([]Event(nil), g.state.Events...)
	if g.state.Turn != nil {
		t := *g.state.Turn
		s.Turn = &t
	}
	if g.state.Shot != nil {
		sh := *g.state.Shot
		s.Shot = &sh
	}
	return s
}
func (g *Game) broadcast() {
	if g.hub != nil {
		g.hub.Broadcast(g.state.ID)
	}
}
