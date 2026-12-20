package main

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/blavingadtheplushie/graphwar-web/internal/game"
)

type server struct {
	hub    *game.Hub
	static http.Handler
}
type createRequest struct {
	Name    string    `json:"name"`
	Mode    game.Mode `json:"mode"`
	Private bool      `json:"private"`
}
type playerRequest struct {
	PlayerID string `json:"player_id"`
}
type joinRequest struct {
	Name string `json:"name"`
}
type fireRequest struct {
	PlayerID   string  `json:"player_id"`
	Expression string  `json:"expression"`
	Angle      float64 `json:"angle"`
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func writeError(w http.ResponseWriter, err error) {
	writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
}
func decode(r *http.Request, dest any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 16384))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dest); err != nil {
		return errors.New("invalid JSON request")
	}
	return nil
}
func (s *server) state(w http.ResponseWriter, g *game.Game, playerID string) {
	writeJSON(w, 200, map[string]any{"state": g.Snapshot(playerID), "player_id": playerID})
}
func (s *server) requireGame(w http.ResponseWriter, r *http.Request) (*game.Game, bool) {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) < 3 {
		writeError(w, errors.New("game not found"))
		return nil, false
	}
	g := s.hub.Get(parts[2])
	if g == nil {
		writeError(w, errors.New("game not found"))
		return nil, false
	}
	return g, true
}

func (s *server) handleAPI(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/api/health" {
		writeJSON(w, 200, map[string]bool{"ok": true})
		return
	}
	if r.URL.Path == "/api/games" && r.Method == http.MethodPost {
		var req createRequest
		if err := decode(r, &req); err != nil {
			writeError(w, err)
			return
		}
		if req.Mode == "" {
			req.Mode = game.ModeFunction
		}
		g, pid, err := s.hub.Create(req.Name, req.Mode, req.Private)
		if err != nil {
			writeError(w, err)
			return
		}
		s.state(w, g, pid)
		return
	}
	g, ok := s.requireGame(w, r)
	if !ok {
		return
	}
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	action := "state"
	if len(parts) > 3 {
		action = parts[3]
	}
	if action == "state" && r.Method == http.MethodGet {
		s.state(w, g, r.URL.Query().Get("player_id"))
		return
	}
	if action == "events" && r.Method == http.MethodGet {
		s.events(w, r, g)
		return
	}
	if r.Method != http.MethodPost {
		writeError(w, errors.New("method not allowed"))
		return
	}
	switch action {
	case "join":
		var req joinRequest
		if err := decode(r, &req); err != nil {
			writeError(w, err)
			return
		}
		pid, err := g.Join(req.Name)
		if err != nil {
			writeError(w, err)
			return
		}
		s.state(w, g, pid)
	case "bots":
		var req playerRequest
		if err := decode(r, &req); err != nil {
			writeError(w, err)
			return
		}
		if err := g.AddBot(req.PlayerID); err != nil {
			writeError(w, err)
			return
		}
		s.state(w, g, req.PlayerID)
	case "start":
		var req playerRequest
		if err := decode(r, &req); err != nil {
			writeError(w, err)
			return
		}
		if err := g.Start(req.PlayerID); err != nil {
			writeError(w, err)
			return
		}
		s.state(w, g, req.PlayerID)
	case "restart":
		var req playerRequest
		if err := decode(r, &req); err != nil {
			writeError(w, err)
			return
		}
		if err := g.Restart(req.PlayerID); err != nil {
			writeError(w, err)
			return
		}
		s.state(w, g, req.PlayerID)
	case "preview":
		var req fireRequest
		if err := decode(r, &req); err != nil {
			writeError(w, err)
			return
		}
		points, err := g.Preview(req.PlayerID, req.Expression, req.Angle)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, 200, map[string]any{"points": points})
	case "fire":
		var req fireRequest
		if err := decode(r, &req); err != nil {
			writeError(w, err)
			return
		}
		if err := g.Fire(req.PlayerID, req.Expression, req.Angle); err != nil {
			writeError(w, err)
			return
		}
		s.state(w, g, req.PlayerID)
	default:
		writeError(w, errors.New("unknown endpoint"))
	}
}

func (s *server) events(w http.ResponseWriter, r *http.Request, g *game.Game) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, errors.New("streaming unavailable"))
		return
	}
	playerID := r.URL.Query().Get("player_id")
	_, updates, cancel := s.hub.Subscribe(g.Snapshot("").ID, playerID)
	defer cancel()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	send := func() bool {
		payload, err := json.Marshal(g.Snapshot(playerID))
		if err != nil {
			return false
		}
		if _, err = w.Write([]byte("event: state\ndata: " + string(payload) + "\n\n")); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}
	if !send() {
		return
	}
	heartbeat := time.NewTicker(20 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-updates:
			if !send() {
				return
			}
		case <-heartbeat.C:
			if _, err := w.Write([]byte(": keepalive\n\n")); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	s := &server{hub: game.NewHub(), static: http.FileServer(http.Dir("web"))}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/", s.handleAPI)
	mux.Handle("/", s.static)
	log.Printf("Graph/War listening on http://0.0.0.0:%s", port)
	log.Fatal(http.ListenAndServe(":"+port, mux))
}
