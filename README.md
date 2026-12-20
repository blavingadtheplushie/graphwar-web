# GRAPH/WAR

A modern, browser-based remake of [Graphwar](https://github.com/catabriga/graphwar): turn-based mathematical artillery with a Go backend and a dependency-free Canvas frontend.

![GRAPH/WAR battlefield](docs/game.png)

## Play

- **Quick match:** you and three server-controlled bots.
- **Private rooms:** share a six-character room code, add bots, and play with up to eight players.
- **Three modes:** classic functions, first-order ODEs, and second-order ODEs with launch angle.
- **Real artillery:** server-side expression parsing, RK4 integration, swept collision detection, destructible terrain, persistent craters and shot trails.
- **Live updates:** Server-Sent Events with polling fallback; responsive desktop/mobile UI and WebAudio effects.

## Run locally

Requires Go 1.22+ and no other dependencies.

```sh
go test ./...
go run ./cmd/server
```

Open <http://localhost:8080>. Set `PORT` to use another port.

## Docker

```sh
docker build -t graphwar-web .
docker run --rm -p 8080:8080 graphwar-web
```

## Function syntax

Enter only the right-hand side, for example `sin(x/4)*3` or `-(x^2)/40+8`.

- Operators: `+ - * / ^`, parentheses, and implicit multiplication (`2x`).
- Functions: `sin cos tan asin acos atan sqrt abs ln log exp floor ceil min max`.
- Constants: `pi`, `e`.
- Variables: `x` in function mode; `x, y` in `y' = f(x,y)`; `x, y, v` in `y'' = f(x,y,v)` where `v = y'`.

The backend never evaluates source code: expressions are lexed into a bounded AST and evaluated numerically.

## Project layout

```text
cmd/server/       HTTP API, static server and SSE
internal/game/    parser, game state, trajectories, bots and rooms
web/              HTML, CSS and Canvas frontend (no build step)
docs/             screenshots
```

## Credits and license

Original Graphwar by Lucas Catabriga Rocha and contributors. This is an independent web remake inspired by its gameplay and documentation; no original Java assets are used.

Licensed under **GNU GPL v3**, matching the original project. See [LICENSE](LICENSE).
