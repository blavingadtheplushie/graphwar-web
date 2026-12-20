# GRAPHWAR

A browser remake of [Graphwar](https://github.com/catabriga/graphwar), with a Go backend and a dependency-free Canvas frontend.

![Graphwar battlefield](docs/game.png)

## The game

- **One classic mode:** `y = f(x)`, translated through the active soldier and mirrored for the right-hand team.
- **One touch, one elimination:** shots stop at the first soldier touched. No health bars or splash damage.
- **Cinematic hits:** the camera zooms toward the impact and the explosion plays in slow motion.
- **Minimal battlefield:** a close-up Cartesian plane, colored dots and randomly generated circular obstacles.
- **Per-soldier memory:** each soldier restores its own last fired formula on its next turn.
- **Quick matches:** two soldiers per player, you and three server-controlled bots.
- **Private rooms:** up to eight players, with bots if needed. Live updates over Server-Sent Events.
- **Server-authoritative:** safe expression parsing, trajectory calculation and collision detection in Go.

## Run

Requires Go 1.22+, with no external Go or JavaScript dependencies.

```sh
go run ./cmd/server
```

Open http://localhost:8080. Set `PORT` to change the listening port.

```sh
go test ./...
docker build -t graphwar-web .
docker run --rm -p 8080:8080 graphwar-web
```

## Controls

Enter a function such as `sin(x/4)*3`, `0.08*x^2` or `sqrt(abs(x))`, then **Fire**. The marked dot is the active soldier. A shot stops on terrain, a soldier, or the edge of the plane.

Supported operations: `+ - * / ^`, parentheses, implicit multiplication, `x`, `pi`, `e`, and `sin cos tan asin acos atan sqrt abs ln log exp floor ceil min max`.

## Structure

```text
cmd/server/       HTTP API and SSE server
internal/game/    game state, safe parser, trajectories, collisions and bots
web/              responsive HTML/CSS/Canvas client, no build step
docs/             browser screenshots
```

## Credits and license

Original Graphwar by Lucas Catabriga Rocha and contributors. This independent remake follows its classic function mode and visual language; no original Java assets are used.

Licensed under **GNU GPL v3**, matching the original project. See [LICENSE](LICENSE).
