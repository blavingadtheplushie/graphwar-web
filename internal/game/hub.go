package game

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
	"time"
)

func newID(prefix string) string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
	}
	return prefix + "-" + hex.EncodeToString(b)
}

func newCode() string {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		return "GRAPH1"
	}
	for i := range b {
		b[i] = alphabet[int(b[i])%len(alphabet)]
	}
	return string(b)
}

type subscriber struct {
	id string
	ch chan struct{}
}

type Hub struct {
	mu    sync.RWMutex
	games map[string]*Game
	codes map[string]string
	subs  map[string]map[string]subscriber
}

func NewHub() *Hub {
	h := &Hub{games: map[string]*Game{}, codes: map[string]string{}, subs: map[string]map[string]subscriber{}}
	go func() {
		ticker := time.NewTicker(200 * time.Millisecond)
		for range ticker.C {
			h.mu.RLock()
			games := make([]*Game, 0, len(h.games))
			for _, g := range h.games {
				games = append(games, g)
			}
			h.mu.RUnlock()
			for _, g := range games {
				g.Tick()
			}
		}
	}()
	return h
}

func (h *Hub) Create(name string, mode Mode, private bool) (*Game, string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	code := newCode()
	for h.codes[code] != "" {
		code = newCode()
	}
	id := newID("g")
	g, pid, err := newGame(id, code, name, mode, private, h)
	if err != nil {
		return nil, "", err
	}
	h.games[id] = g
	h.codes[code] = id
	return g, pid, nil
}

func (h *Hub) Get(idOrCode string) *Game {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if g := h.games[idOrCode]; g != nil {
		return g
	}
	return h.games[h.codes[strings.ToUpper(idOrCode)]]
}

func (h *Hub) Subscribe(gameID, playerID string) (string, <-chan struct{}, func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	id := newID("sub")
	if h.subs[gameID] == nil {
		h.subs[gameID] = map[string]subscriber{}
	}
	ch := make(chan struct{}, 1)
	h.subs[gameID][id] = subscriber{id: id, ch: ch}
	return id, ch, func() { h.mu.Lock(); delete(h.subs[gameID], id); h.mu.Unlock() }
}

func (h *Hub) Broadcast(gameID string) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, sub := range h.subs[gameID] {
		select {
		case sub.ch <- struct{}{}:
		default:
		}
	}
}
