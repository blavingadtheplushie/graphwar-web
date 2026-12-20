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
	MinX         = -25.0
	MaxX         = 25.0
	MinY         = -15.0
	MaxY         = 15.0
	TurnDuration = 60 * time.Second
)

type Mode string

const (
	ModeFunction Mode = "function"
	ModeODE1     Mode = "ode1"
	ModeODE2     Mode = "ode2"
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
	Mode       Mode       `json:"mode"`
	Round      int        `json:"round"`
	YouID      string     `json:"you_id,omitempty"`
	Players    []*Player  `json:"players"`
	Soldiers   []*Soldier `json:"soldiers"`
	Terrain    []Point    `json:"terrain"`
	Craters    []Point    `json:"craters"`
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

func validMode(mode Mode) bool { return mode == ModeFunction || mode == ModeODE1 || mode == ModeODE2 }

func newGame(id, code, name string, mode Mode, private bool, hub *Hub) (*Game, string, error) {
	if !validMode(mode) {
		return nil, "", fmt.Errorf("unknown game mode")
	}
	g := &Game{rng: rand.New(rand.NewSource(time.Now().UnixNano())), hub: hub, createdAt: time.Now(), lastActive: time.Now()}
	g.state = State{ID: id, Code: code, Phase: "lobby", Mode: mode, Round: 1, WinnerTeam: -1, Terrain: []Point{}, Craters: []Point{}, Trails: []Trail{}, Events: []Event{}}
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
var teamColors = []string{"#ff6b57", "#24b8c7"}

func (g *Game) addPlayerLocked(id, name string, bot bool) {
	team := 0
	if len(g.state.Players)%2 == 1 {
		team = 1
	}
	g.state.Players = append(g.state.Players, &Player{ID: id, Name: name, Team: team, Color: teamColors[team], Bot: bot, Connected: true})
}

func (g *Game) addEventLocked(text string) {
	id := 1
	if len(g.state.Events) > 0 {
		id = g.state.Events[len(g.state.Events)-1].ID + 1
	}
	g.state.Events = append(g.state.Events, Event{ID: id, Text: text, AtUnixMS: time.Now().UnixMilli()})
	if len(g.state.Events) > 60 {
		g.state.Events = g.state.Events[len(g.state.Events)-60:]
	}
}

func (g *Game) generateTerrainLocked() {
	g.state.Terrain = nil
	g.state.Craters = nil
	// A few overlapping islands make readable, destructible cover without sealing the map.
	for side := -1; side <= 1; side += 2 {
		baseX := float64(side) * (5 + g.rng.Float64()*5)
		baseY := -7 + g.rng.Float64()*12
		for i := 0; i < 4; i++ {
			g.state.Terrain = append(g.state.Terrain, Point{X: baseX + (g.rng.Float64()-.5)*5, Y: baseY + (g.rng.Float64()-.5)*6, R: 1.8 + g.rng.Float64()*2.2})
		}
	}
	if g.rng.Intn(2) == 0 {
		g.state.Terrain = append(g.state.Terrain, Point{X: (g.rng.Float64() - .5) * 3, Y: -4 + g.rng.Float64()*8, R: 2.2 + g.rng.Float64()*1.4})
	}
}

func (g *Game) spawnSoldiersLocked() {
	g.state.Soldiers = nil
	for pi, p := range g.state.Players {
		p.Alive = 2
		p.nextSoldier = 0
		for s := 0; s < 2; s++ {
			var x, y float64
			for attempt := 0; attempt < 100; attempt++ {
				x = 7 + g.rng.Float64()*15
				if p.Team == 0 {
					x = -x
				}
				y = -11 + g.rng.Float64()*22
				if g.positionFree(x, y, 0.75) {
					break
				}
			}
			g.state.Soldiers = append(g.state.Soldiers, &Soldier{ID: fmt.Sprintf("s-%d-%d", pi, s), PlayerID: p.ID, Team: p.Team, X: x, Y: y, Alive: true})
		}
	}
}

func (g *Game) positionFree(x, y, radius float64) bool {
	if x-radius < MinX || x+radius > MaxX || y-radius < MinY || y+radius > MaxY {
		return false
	}
	if g.terrainCollision(x, y) {
		return false
	}
	for _, s := range g.state.Soldiers {
		if math.Hypot(s.X-x, s.Y-y) < radius+1.2 {
			return false
		}
	}
	return true
}

func (g *Game) terrainCollision(x, y float64) bool {
	inside := false
	for _, c := range g.state.Terrain {
		if math.Hypot(x-c.X, y-c.Y) <= c.R {
			inside = true
			break
		}
	}
	if !inside {
		return false
	}
	for _, c := range g.state.Craters {
		if math.Hypot(x-c.X, y-c.Y) <= c.R {
			return false
		}
	}
	return true
}

func (g *Game) startLocked() {
	g.state.Phase = "playing"
	g.state.WinnerTeam = -1
	g.state.Shot = nil
	g.state.Trails = nil
	g.turnIndex = -1
	g.generateTerrainLocked()
	g.spawnSoldiersLocked()
	g.addEventLocked("Battle started. Make every function count.")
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
	s.Craters = append([]Point(nil), g.state.Craters...)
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
