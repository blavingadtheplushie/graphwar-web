(() => {
  "use strict";
  const $ = (selector, root = document) => root.querySelector(selector);
  const $$ = (selector, root = document) => [...root.querySelectorAll(selector)];
  const API = "/api";
  const TEAM_COLORS = ["#ff6b5f", "#42c8d4"];
  const MODE_NAMES = { function: "FUNCTION", ode1: "FIRST-ORDER ODE", ode2: "SECOND-ORDER ODE" };
  const MODE_NOTES = {
    function: "The shot starts at your active soldier. Coral fires right; cyan fires left.",
    ode1: "Your expression controls slope. Use x and the current y to bend the shot as it travels.",
    ode2: "Your expression controls acceleration. Use x, y and velocity v; set the launch angle below."
  };
  const MODE_EQUATIONS = { function: "f(x) → trajectory", ode1: "dy/dx = f(x, y)", ode2: "d²y/dx² = f(x, y, v)" };
  const ui = {
    landing: $("#landing-screen"), game: $("#game-screen"), name: $("#player-name"), nameCount: $("#name-count"),
    deployForm: $("#deploy-form"), quick: $("#quick-match"), private: $("#create-private"), join: $("#join-room"),
    joinCode: $("#join-code"), landingError: $("#landing-error"), systemStatus: $("#system-status"),
    round: $("#round-number"), mode: $("#game-mode"), roomCode: $("#room-code"), turnKicker: $("#turn-kicker"),
    turnTitle: $("#turn-title"), turnTimer: $("#turn-timer"), turnClock: $("#turn-clock"), canvas: $("#game-canvas"),
    canvasFrame: $("#canvas-frame"), coordinates: $("#coordinate-readout"), connection: $("#connection-pill"),
    turnOrder: $("#turn-order"), playerCount: $("#player-count"), eventFeed: $("#event-feed"), lastShot: $("#last-shot-label"),
    fireForm: $("#fire-form"), equation: $("#equation-input"), equationPrefix: $("#equation-prefix"), angleField: $("#angle-field"),
    angle: $("#angle-input"), preview: $("#preview-button"), fire: $("#fire-button"), consoleStatus: $("#console-status"),
    consoleError: $("#console-error"), fieldNote: $("#field-note"), fieldNoteEquation: $("#field-note-equation"),
    addBots: $("#add-bots"), start: $("#start-game"), restart: $("#restart-game"), help: $("#help-modal"),
    winner: $("#winner-overlay"), winnerTitle: $("#winner-title"), winnerSummary: $("#winner-summary"),
    winnerRestart: $("#winner-restart"), toast: $("#toast")
  };
  const app = {
    state: null, playerId: null, eventSource: null, pollTimer: null, toastTimer: null,
    previewPoints: [], previewSignature: "", busy: false, sound: readStorage("graphwar.sound", "true") !== "false",
    audio: null, shotAnimation: null, localTrails: [], completedShots: new Set(), explosions: [],
    animationFrame: 0, lastClockSecond: -1, previousFocus: null, inGame: false
  };
  const ctx = ui.canvas.getContext("2d");
  const terrainCanvas = document.createElement("canvas");
  const view = { width: 0, height: 0, scale: 1, cx: 0, cy: 0, dpr: 1 };

  function readStorage(key, fallback = "") { try { return localStorage.getItem(key) ?? fallback; } catch { return fallback; } }
  function writeStorage(key, value) { try { localStorage.setItem(key, value); } catch { /* optional */ } }
  function sessionRead(key) { try { return sessionStorage.getItem(key) || ""; } catch { return ""; } }
  function sessionWrite(key, value) { try { sessionStorage.setItem(key, value); } catch { /* optional */ } }
  function playerColor(player) {
    if (player && /^#[0-9a-f]{6}$/i.test(player.color || "")) return player.color;
    return TEAM_COLORS[player?.team === 1 ? 1 : 0];
  }
  function selectedMode() { return $("input[name='mode']:checked")?.value || "function"; }
  function cleanExpression(value) { return String(value || "").trim().replace(/^y(?:''|′′|′|')?\s*=\s*/i, ""); }
  function shotKey(shot) { return shot ? [shot.player_id, shot.started_unix_ms, shot.expression, shot.points?.length].join("|") : ""; }
  function currentPlayer() { return app.state?.players?.find(player => player.id === app.playerId); }
  function isHost() { return Boolean(app.state && app.playerId && app.state.host_id === app.playerId); }
  function isMyTurn() { return app.state?.phase === "playing" && app.state.turn?.player_id === app.playerId; }

  async function api(path, options = {}) {
    const request = { method: options.method || "GET", headers: { Accept: "application/json" }, cache: "no-store" };
    if (options.body !== undefined) {
      request.method = options.method || "POST";
      request.headers["Content-Type"] = "application/json";
      request.body = JSON.stringify(options.body);
    }
    let response;
    try { response = await fetch(path, request); }
    catch { throw new Error("Cannot reach the game server. Check your connection and try again."); }
    const text = await response.text();
    let data = {};
    if (text) { try { data = JSON.parse(text); } catch { if (!response.ok) throw new Error(`Server returned ${response.status}.`); } }
    if (!response.ok) throw new Error(data.error || `Request failed (${response.status}).`);
    return data;
  }
  function setLandingBusy(busy) {
    app.busy = busy;
    [ui.quick, ui.private, ui.join].forEach(button => { button.disabled = busy; });
    ui.quick.querySelector("strong").textContent = busy ? "DEPLOYING…" : "QUICK MATCH";
  }
  function showLandingError(message = "") { ui.landingError.textContent = message; ui.landingError.hidden = !message; }
  function showConsoleError(message = "") { ui.consoleError.textContent = message; ui.consoleError.hidden = !message; }
  function toast(message) {
    clearTimeout(app.toastTimer); ui.toast.textContent = message; ui.toast.hidden = false;
    app.toastTimer = setTimeout(() => { ui.toast.hidden = true; }, 2600);
  }

  async function createGame(isPrivate) {
    const name = ui.name.value.trim();
    if (!name) { showLandingError("Choose a callsign before deploying."); ui.name.focus(); return; }
    showLandingError(); setLandingBusy(true); ensureAudio(); playSound("click");
    try {
      const data = await api(`${API}/games`, { body: { name, mode: selectedMode(), private: isPrivate } });
      if (!data.state || !data.player_id) throw new Error("The server returned an incomplete game response.");
      app.playerId = data.player_id;
      sessionWrite(`graphwar.player.${data.state.id}`, data.player_id);
      writeStorage("graphwar.name", name);
      enterGame(data.state);
      if (isPrivate) toast("Room created. Copy the code and invite your rival.");
    } catch (error) { showLandingError(error.message); }
    finally { setLandingBusy(false); }
  }
  async function joinGame() {
    const code = ui.joinCode.value.trim().toUpperCase();
    const name = ui.name.value.trim();
    if (!name) { showLandingError("Choose a callsign before joining."); ui.name.focus(); return; }
    if (!code) { showLandingError("Enter the room code from your invite."); ui.joinCode.focus(); return; }
    showLandingError(); setLandingBusy(true); ensureAudio();
    try {
      const data = await api(`${API}/games/${encodeURIComponent(code)}/join`, { body: { name } });
      if (!data.state || !data.player_id) throw new Error("The server returned an incomplete join response.");
      app.playerId = data.player_id;
      sessionWrite(`graphwar.player.${data.state.id}`, data.player_id);
      writeStorage("graphwar.name", name);
      enterGame(data.state);
    } catch (error) { showLandingError(error.message); }
    finally { setLandingBusy(false); }
  }

  function enterGame(state) {
    closeStreams(); app.inGame = true; app.localTrails = []; app.completedShots.clear(); app.explosions = [];
    app.shotAnimation = null; app.previewPoints = []; ui.landing.hidden = true; ui.game.hidden = false;
    ui.winner.hidden = true; showConsoleError(); applyState(state);
    const url = new URL(location.href); url.search = ""; url.searchParams.set("game", state.id);
    history.replaceState({}, "", url); startStreams(); resizeCanvas();
    cancelAnimationFrame(app.animationFrame); app.animationFrame = requestAnimationFrame(drawFrame); window.scrollTo(0, 0);
  }
  function leaveGame() {
    closeStreams(); app.inGame = false; app.state = null; app.shotAnimation = null; app.previewPoints = [];
    cancelAnimationFrame(app.animationFrame); ui.game.hidden = true; ui.winner.hidden = true; ui.landing.hidden = false;
    history.replaceState({}, "", location.pathname); showLandingError(); window.scrollTo(0, 0);
  }
  function closeStreams() {
    if (app.eventSource) { app.eventSource.close(); app.eventSource = null; }
    if (app.pollTimer) { clearInterval(app.pollTimer); app.pollTimer = null; }
  }
  function setConnection(kind, label) {
    ui.connection.classList.toggle("live", kind === "live"); ui.connection.classList.toggle("offline", kind === "offline");
    $("span", ui.connection).textContent = label;
  }
  function startStreams() {
    closeStreams(); if (!app.state) return; setConnection("", "CONNECTING");
    const id = encodeURIComponent(app.state.id), player = encodeURIComponent(app.playerId || "");
    if ("EventSource" in window) {
      const source = new EventSource(`${API}/games/${id}/events?player_id=${player}`); app.eventSource = source;
      source.addEventListener("open", () => {
        if (app.eventSource !== source) return; setConnection("live", "LIVE / SSE");
        if (app.pollTimer) { clearInterval(app.pollTimer); app.pollTimer = null; }
      });
      source.addEventListener("state", event => {
        if (app.eventSource !== source) return;
        try { applyState(JSON.parse(event.data)); setConnection("live", "LIVE / SSE"); }
        catch { setConnection("offline", "BAD STATE"); }
      });
      source.addEventListener("error", () => {
        if (app.eventSource !== source) return; setConnection("offline", "RECONNECTING"); startPolling();
      });
    } else startPolling();
  }
  function startPolling() {
    if (app.pollTimer || !app.inGame) return; setConnection("offline", "POLLING");
    app.pollTimer = setInterval(pollState, 2500);
  }
  async function pollState() {
    if (!app.state || !app.inGame) return;
    try {
      const state = await api(`${API}/games/${encodeURIComponent(app.state.id)}?player_id=${encodeURIComponent(app.playerId || "")}`);
      applyState(state);
      if (!app.eventSource || app.eventSource.readyState === EventSource.CLOSED) setConnection("offline", "POLLING");
    } catch { setConnection("offline", "RECONNECTING"); }
  }

  function applyState(next) {
    if (!next || !next.id) return;
    const previous = app.state;
    if (previous && previous.id !== next.id) {
      app.localTrails = []; app.completedShots.clear(); app.explosions = []; app.shotAnimation = null;
    }
    if (next.you_id) app.playerId = next.you_id;
    app.state = next;
    rebuildTerrain();
    const nextShotKey = shotKey(next.shot);
    if (nextShotKey && !app.completedShots.has(nextShotKey) && nextShotKey !== shotKey(app.shotAnimation?.shot)) {
      finalizeActiveShot(false);
      const duration = Math.max(100, Number(next.shot.duration_ms) || 2500);
      const started = Number(next.shot.started_unix_ms) || Date.now();
      const elapsed = Math.max(0, Date.now() - started);
      app.shotAnimation = { shot: next.shot, key: nextShotKey, localStart: performance.now() - elapsed, duration, done: false };
      app.previewPoints = [];
      if (elapsed < duration) playSound("fire");
    } else if (!nextShotKey && app.shotAnimation) finalizeActiveShot(true);
    if (previous?.turn?.soldier_id !== next.turn?.soldier_id || previous?.turn?.player_id !== next.turn?.player_id) {
      app.previewPoints = []; app.previewSignature = ""; showConsoleError();
    }
    if (next.phase !== "finished") ui.winner.hidden = true;
    if (previous?.phase !== "finished" && next.phase === "finished") playSound("winner");
    renderState();
  }
  function finalizeActiveShot(withExplosion) {
    const animation = app.shotAnimation; if (!animation) return;
    if (animation.shot.points?.length && !app.completedShots.has(animation.key)) {
      app.completedShots.add(animation.key);
      app.localTrails.push({ player_id: animation.shot.player_id, points: animation.shot.points, key: animation.key });
      if (withExplosion) createExplosion(animation.shot);
    }
    app.shotAnimation = null;
  }
  function renderState() {
    const state = app.state; if (!state) return;
    const players = Array.isArray(state.players) ? state.players : [];
    const active = players.find(player => player.id === state.turn?.player_id), me = currentPlayer();
    ui.round.textContent = String(state.round || 1).padStart(2, "0");
    ui.mode.textContent = MODE_NAMES[state.mode] || String(state.mode || "FUNCTION").toUpperCase();
    ui.roomCode.textContent = state.code || state.id || "------";
    ui.equationPrefix.textContent = state.mode === "ode2" ? "y″ =" : state.mode === "ode1" ? "y′ =" : "y =";
    ui.angleField.hidden = state.mode !== "ode2";
    ui.fieldNote.textContent = MODE_NOTES[state.mode] || MODE_NOTES.function;
    ui.fieldNoteEquation.textContent = MODE_EQUATIONS[state.mode] || MODE_EQUATIONS.function;
    ui.playerCount.textContent = `${players.length} PLAYER${players.length === 1 ? "" : "S"}`;
    if (state.phase === "lobby") {
      ui.turnKicker.textContent = "PRIVATE DEPLOYMENT";
      ui.turnTitle.textContent = isHost() ? "Assemble your squad." : "Waiting for the host.";
    } else if (state.phase === "finished") {
      ui.turnKicker.textContent = "MATCH COMPLETE";
      ui.turnTitle.textContent = state.winner_team >= 0 ? `${state.winner_team === 0 ? "Coral" : "Cyan"} takes the field.` : "The field falls silent.";
    } else if (state.phase === "resolving") {
      ui.turnKicker.textContent = "TRAJECTORY IN MOTION"; ui.turnTitle.textContent = `${active?.name || "A player"} fired.`;
    } else if (isMyTurn()) {
      ui.turnKicker.textContent = "YOUR TURN / MAKE IT COUNT"; ui.turnTitle.textContent = "Write your trajectory.";
    } else {
      ui.turnKicker.textContent = "OPPONENT CALCULATING"; ui.turnTitle.textContent = `${active?.name || "Waiting for a player"} has the chalk.`;
    }
    ui.turnOrder.replaceChildren();
    players.forEach((player, index) => {
      const row = document.createElement("div");
      row.className = `player-row${player.id === state.turn?.player_id && state.phase !== "finished" ? " active" : ""}${player.alive === 0 ? " dead" : ""}`;
      const swatch = document.createElement("span"); swatch.className = "player-swatch";
      swatch.style.backgroundColor = playerColor(player); swatch.textContent = String(index + 1).padStart(2, "0");
      const info = document.createElement("div"); info.className = "player-info";
      const name = document.createElement("strong"); name.textContent = String(player.name || "Unnamed");
      const detail = document.createElement("small");
      detail.textContent = `${player.id === app.playerId ? "YOU · " : ""}${player.bot ? "BOT · " : ""}${player.alive ?? 0} UNIT${player.alive === 1 ? "" : "S"}`;
      info.append(name, detail);
      const kills = document.createElement("span"); kills.className = "player-kills";
      const killNumber = document.createElement("strong"); killNumber.textContent = String(Number(player.kills) || 0);
      kills.append(killNumber, document.createTextNode("KO")); row.append(swatch, info, kills);
      if (player.id === state.turn?.player_id && state.phase !== "finished") { const pip = document.createElement("i"); pip.className = "active-pip"; row.append(pip); }
      ui.turnOrder.append(row);
    });
    if (!players.length) ui.turnOrder.textContent = "No players deployed.";
    const events = Array.isArray(state.events) ? [...state.events].sort((a, b) => (a.id || 0) - (b.id || 0)) : [];
    ui.eventFeed.replaceChildren();
    if (!events.length) { const empty = document.createElement("li"); empty.className = "empty-feed"; empty.textContent = "Waiting for first contact…"; ui.eventFeed.append(empty); }
    events.slice(-40).forEach(event => {
      const item = document.createElement("li"); item.textContent = String(event.text || "");
      const time = document.createElement("time");
      time.textContent = event.at_unix_ms ? new Date(event.at_unix_ms).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" }) : "FIELD LOG";
      item.append(time); ui.eventFeed.append(item);
    });
    ui.eventFeed.scrollTop = ui.eventFeed.scrollHeight;
    const ready = isMyTurn() && !app.busy;
    [ui.equation, ui.angle, ui.preview, ui.fire].forEach(control => { control.disabled = !ready; });
    $$(".quick-functions button").forEach(button => { button.disabled = !ready; });
    ui.consoleStatus.classList.toggle("ready", ready);
    ui.consoleStatus.textContent = state.phase === "lobby" ? "MATCH NOT STARTED" : state.phase === "finished" ? "MATCH COMPLETE" : state.phase === "resolving" ? "SHOT RESOLVING" : ready ? "YOUR SHOT" : "AWAITING TURN";
    ui.addBots.hidden = !(state.phase === "lobby" && isHost());
    ui.start.hidden = !(state.phase === "lobby" && isHost());
    ui.restart.hidden = !(state.phase === "finished" && isHost());
    ui.lastShot.textContent = state.shot?.expression ? `LAST / ${state.shot.expression}` : state.trails?.length ? `${state.trails.length} TRAJECTOR${state.trails.length === 1 ? "Y" : "IES"} RETAINED` : "NO SHOTS FIRED";
    if (state.phase === "finished") showWinner(); else ui.winner.hidden = true;
    updateClock(true); if (!me && state.phase !== "lobby") ui.consoleStatus.textContent = "SPECTATING";
  }
  function showWinner() {
    const state = app.state, team = state.winner_team, won = currentPlayer()?.team === team && team >= 0;
    ui.winnerTitle.replaceChildren();
    const title = team === 0 ? "CORAL" : team === 1 ? "CYAN" : "FIELD";
    ui.winnerTitle.append(document.createTextNode(title), document.createElement("br"), document.createTextNode(team < 0 ? "DRAW." : "PREVAILS."));
    ui.winnerSummary.textContent = team < 0 ? "No squad remains standing." : won ? "Your squad owns the field. Beautifully calculated." : "The field is lost. Recalculate and run it back.";
    ui.winnerRestart.hidden = !isHost(); ui.winner.hidden = false;
  }
  function updateClock(force = false) {
    const second = Math.floor(Date.now() / 1000); if (!force && second === app.lastClockSecond) return;
    app.lastClockSecond = second;
    const deadline = Number(app.state?.turn?.deadline_unix_ms) || 0;
    if (!deadline || !["playing", "resolving"].includes(app.state?.phase)) {
      ui.turnTimer.textContent = "—"; ui.turnClock.classList.remove("urgent"); return;
    }
    const remaining = Math.max(0, Math.ceil((deadline - Date.now()) / 1000));
    ui.turnTimer.textContent = `${String(Math.floor(remaining / 60)).padStart(2, "0")}:${String(remaining % 60).padStart(2, "0")}`;
    ui.turnClock.classList.toggle("urgent", remaining <= 10);
  }

  function payload() {
    const expression = cleanExpression(ui.equation.value);
    const body = { player_id: app.playerId, expression };
    if (app.state?.mode === "ode2") body.angle = Number(ui.angle.value);
    return body;
  }
  function expressionSignature() { const body = payload(); return `${body.expression}|${body.angle ?? ""}|${app.state?.turn?.soldier_id}`; }
  async function previewShot() {
    if (!isMyTurn() || app.busy) return;
    const body = payload();
    if (!body.expression) { showConsoleError("Write an expression first."); ui.equation.focus(); return; }
    if (app.state.mode === "ode2" && !Number.isFinite(body.angle)) { showConsoleError("Enter a valid launch angle."); return; }
    app.busy = true; showConsoleError(); ui.preview.disabled = true; ui.fire.disabled = true; ui.consoleStatus.textContent = "CALCULATING…";
    try {
      const data = await api(`${API}/games/${encodeURIComponent(app.state.id)}/preview`, { body });
      if (!Array.isArray(data.points)) throw new Error("Preview returned no trajectory.");
      app.previewPoints = data.points; app.previewSignature = expressionSignature(); playSound("preview");
      ui.consoleStatus.textContent = `${data.points.length} POINTS PLOTTED`;
    } catch (error) { showConsoleError(error.message); }
    finally { app.busy = false; if (app.state) renderState(); }
  }
  async function fireShot() {
    if (!isMyTurn() || app.busy) return;
    const body = payload();
    if (!body.expression) { showConsoleError("Write an expression first."); ui.equation.focus(); return; }
    if (app.state.mode === "ode2" && !Number.isFinite(body.angle)) { showConsoleError("Enter a valid launch angle."); return; }
    app.busy = true; showConsoleError(); ui.preview.disabled = true; ui.fire.disabled = true; ui.consoleStatus.textContent = "COMMITTING SHOT…";
    try {
      const data = await api(`${API}/games/${encodeURIComponent(app.state.id)}/fire`, { body });
      if (!data.state) throw new Error("Fire returned no game state.");
      app.previewPoints = []; applyState(data.state);
    } catch (error) { showConsoleError(error.message); }
    finally { app.busy = false; if (app.state) renderState(); }
  }
  async function hostAction(action) {
    if (!app.state || app.busy) return;
    app.busy = true;
    try {
      const data = await api(`${API}/games/${encodeURIComponent(app.state.id)}/${action}`, { body: { player_id: app.playerId } });
      if (data.state) applyState(data.state);
      if (action === "restart") { ui.winner.hidden = true; app.previewPoints = []; }
      playSound("click");
    } catch (error) { showConsoleError(error.message); toast(error.message); }
    finally { app.busy = false; if (app.state) renderState(); }
  }
  async function copyInvite() {
    if (!app.state) return;
    const url = new URL(location.origin + location.pathname); url.searchParams.set("join", app.state.code || app.state.id);
    const text = url.toString();
    try {
      if (navigator.clipboard?.writeText) await navigator.clipboard.writeText(text);
      else {
        const area = document.createElement("textarea"); area.value = text; area.style.position = "fixed"; area.style.opacity = "0";
        document.body.append(area); area.select();
        if (!document.execCommand("copy")) throw new Error("copy failed"); area.remove();
      }
      toast(`Invite copied · room ${app.state.code || app.state.id}`); playSound("click");
    } catch { toast(`Room code: ${app.state.code || app.state.id}`); }
  }

  function ensureAudio() {
    if (!app.sound) return null;
    if (!app.audio) { const AudioContext = window.AudioContext || window.webkitAudioContext; if (AudioContext) app.audio = new AudioContext(); }
    if (app.audio?.state === "suspended") app.audio.resume().catch(() => {});
    return app.audio;
  }
  function tone(frequency, duration, type = "sine", volume = .04, delay = 0, endFrequency = null) {
    const audio = ensureAudio(); if (!audio) return;
    const start = audio.currentTime + delay, oscillator = audio.createOscillator(), gain = audio.createGain();
    oscillator.type = type; oscillator.frequency.setValueAtTime(frequency, start);
    if (endFrequency) oscillator.frequency.exponentialRampToValueAtTime(Math.max(1, endFrequency), start + duration);
    gain.gain.setValueAtTime(.0001, start); gain.gain.exponentialRampToValueAtTime(volume, start + .012);
    gain.gain.exponentialRampToValueAtTime(.0001, start + duration);
    oscillator.connect(gain); gain.connect(audio.destination); oscillator.start(start); oscillator.stop(start + duration + .02);
  }
  function playSound(name) {
    if (!app.sound) return;
    if (name === "click") tone(420, .06, "square", .018);
    if (name === "preview") { tone(440, .09, "sine", .025); tone(660, .12, "sine", .025, .08); }
    if (name === "fire") { tone(180, .32, "sawtooth", .045, 0, 48); tone(90, .25, "square", .025, .03, 35); }
    if (name === "impact") { tone(80, .45, "sawtooth", .07, 0, 24); tone(45, .5, "square", .04, .02, 20); }
    if (name === "winner") [0, .12, .24, .4].forEach((delay, i) => tone([330, 440, 550, 660][i], .3, "triangle", .035, delay));
  }
  function updateSoundButtons() {
    $$(".sound-toggle").forEach(button => { button.setAttribute("aria-pressed", String(app.sound)); button.title = app.sound ? "Mute sound" : "Enable sound"; });
  }

  function resizeCanvas() {
    const rect = ui.canvas.getBoundingClientRect(); if (!rect.width || !rect.height) return;
    const dpr = Math.min(window.devicePixelRatio || 1, 2);
    const width = Math.round(rect.width * dpr), height = Math.round(rect.height * dpr);
    if (ui.canvas.width !== width || ui.canvas.height !== height) {
      ui.canvas.width = width; ui.canvas.height = height; terrainCanvas.width = width; terrainCanvas.height = height;
    }
    view.width = rect.width; view.height = rect.height; view.dpr = dpr;
    view.scale = Math.min(rect.width / 50, rect.height / 30);
    view.cx = rect.width / 2; view.cy = rect.height / 2;
    rebuildTerrain();
  }
  function worldToScreen(x, y) { return [view.cx + x * view.scale, view.cy - y * view.scale]; }
  function screenToWorld(x, y) { return [(x - view.cx) / view.scale, (view.cy - y) / view.scale]; }
  function circlePath(context, circle) {
    const [x, y] = worldToScreen(Number(circle.x) || 0, Number(circle.y) || 0);
    context.moveTo(x + (Number(circle.r) || 0) * view.scale, y);
    context.arc(x, y, Math.max(0, (Number(circle.r) || 0) * view.scale), 0, Math.PI * 2);
  }
  function rebuildTerrain() {
    if (!view.width || !app.state) return;
    const terrainCtx = terrainCanvas.getContext("2d");
    terrainCtx.setTransform(view.dpr, 0, 0, view.dpr, 0, 0); terrainCtx.clearRect(0, 0, view.width, view.height);
    terrainCtx.beginPath(); (app.state.terrain || []).forEach(circle => circlePath(terrainCtx, circle));
    terrainCtx.fillStyle = "#282d25"; terrainCtx.fill("nonzero");
    terrainCtx.save(); terrainCtx.clip("nonzero");
    terrainCtx.strokeStyle = "#d9ff4312"; terrainCtx.lineWidth = 1;
    for (let x = -25; x <= 25; x += 2.5) { const a = worldToScreen(x, -15), b = worldToScreen(x, 15); terrainCtx.beginPath(); terrainCtx.moveTo(...a); terrainCtx.lineTo(...b); terrainCtx.stroke(); }
    for (let y = -15; y <= 15; y += 2.5) { const a = worldToScreen(-25, y), b = worldToScreen(25, y); terrainCtx.beginPath(); terrainCtx.moveTo(...a); terrainCtx.lineTo(...b); terrainCtx.stroke(); }
    terrainCtx.restore();
    terrainCtx.globalCompositeOperation = "destination-out"; terrainCtx.beginPath();
    (app.state.craters || []).forEach(circle => circlePath(terrainCtx, circle)); terrainCtx.fill(); terrainCtx.globalCompositeOperation = "source-over";
    terrainCtx.beginPath(); (app.state.terrain || []).forEach(circle => circlePath(terrainCtx, circle));
    terrainCtx.strokeStyle = "#11150f"; terrainCtx.lineWidth = 1.5; terrainCtx.stroke();
    terrainCtx.beginPath(); (app.state.craters || []).forEach(circle => circlePath(terrainCtx, circle));
    terrainCtx.strokeStyle = "#11150f"; terrainCtx.lineWidth = 1.2; terrainCtx.stroke();
  }

  function drawGrid() {
    ctx.fillStyle = "#f8f6ef"; ctx.fillRect(0, 0, view.width, view.height);
    for (let x = -25; x <= 25; x += 1) {
      const a = worldToScreen(x, -15), b = worldToScreen(x, 15), major = x % 5 === 0;
      ctx.beginPath(); ctx.moveTo(...a); ctx.lineTo(...b); ctx.strokeStyle = major ? "#d4d2c7" : "#e6e3d9";
      ctx.lineWidth = major ? .8 : .55; ctx.stroke();
    }
    for (let y = -15; y <= 15; y += 1) {
      const a = worldToScreen(-25, y), b = worldToScreen(25, y), major = y % 5 === 0;
      ctx.beginPath(); ctx.moveTo(...a); ctx.lineTo(...b); ctx.strokeStyle = major ? "#d4d2c7" : "#e6e3d9";
      ctx.lineWidth = major ? .8 : .55; ctx.stroke();
    }
    const origin = worldToScreen(0, 0);
    ctx.strokeStyle = "#8f9187"; ctx.lineWidth = 1.15; ctx.beginPath(); ctx.moveTo(0, origin[1]); ctx.lineTo(view.width, origin[1]);
    ctx.moveTo(origin[0], 0); ctx.lineTo(origin[0], view.height); ctx.stroke();
    ctx.fillStyle = "#777b70"; ctx.font = `${Math.max(7, Math.min(9, view.scale * .35))}px ${getComputedStyle(document.documentElement).getPropertyValue("--mono")}`;
    ctx.textAlign = "center"; ctx.textBaseline = "top";
    for (let x = -20; x <= 20; x += 5) { if (!x) continue; const p = worldToScreen(x, 0); ctx.fillText(String(x), p[0], p[1] + 6); }
    ctx.textAlign = "right"; ctx.textBaseline = "middle";
    for (let y = -10; y <= 10; y += 5) { if (!y) continue; const p = worldToScreen(0, y); ctx.fillText(String(y), p[0] - 7, p[1]); }
    ctx.fillStyle = "#777b70"; ctx.textAlign = "left"; ctx.fillText("0", origin[0] + 5, origin[1] + 11);
    const xLabel = worldToScreen(24.4, 0), yLabel = worldToScreen(0, 14.3);
    ctx.font = `italic 11px ${getComputedStyle(document.documentElement).getPropertyValue("--mono")}`; ctx.fillText("x", xLabel[0], xLabel[1] - 10); ctx.fillText("y", yLabel[0] + 8, yLabel[1]);
  }
  function drawPath(points, color, width = 1.5, dash = [], alpha = 1, limit = points?.length || 0) {
    if (!points || limit < 2) return;
    ctx.save(); ctx.globalAlpha = alpha; ctx.strokeStyle = color; ctx.lineWidth = width; ctx.setLineDash(dash);
    ctx.lineJoin = "round"; ctx.lineCap = "round"; ctx.beginPath();
    let drawing = false;
    for (let i = 0; i < Math.min(limit, points.length); i++) {
      const point = points[i]; if (!Array.isArray(point) || !Number.isFinite(Number(point[0])) || !Number.isFinite(Number(point[1]))) { drawing = false; continue; }
      const p = worldToScreen(Number(point[0]), Number(point[1]));
      if (!drawing) { ctx.moveTo(...p); drawing = true; } else ctx.lineTo(...p);
    }
    ctx.stroke(); ctx.restore();
  }
  function drawSoldier(soldier, now) {
    const player = app.state.players?.find(item => item.id === soldier.player_id);
    const color = playerColor(player), active = soldier.id === app.state.turn?.soldier_id && soldier.alive && app.state.phase !== "finished";
    const [x, y] = worldToScreen(soldier.x, soldier.y), size = Math.max(7, Math.min(11, view.scale * .48));
    ctx.save(); ctx.translate(x, y);
    if (!soldier.alive) {
      ctx.globalAlpha = .45; ctx.strokeStyle = "#55594f"; ctx.lineWidth = 1.5;
      ctx.beginPath(); ctx.moveTo(-size * .55, -size * .55); ctx.lineTo(size * .55, size * .55); ctx.moveTo(size * .55, -size * .55); ctx.lineTo(-size * .55, size * .55); ctx.stroke(); ctx.restore(); return;
    }
    if (active) {
      const pulse = 1 + Math.sin(now / 250) * .08;
      ctx.strokeStyle = color; ctx.lineWidth = 1.2; ctx.globalAlpha = .65; ctx.beginPath(); ctx.arc(0, -size * .3, size * 1.25 * pulse, 0, Math.PI * 2); ctx.stroke();
      ctx.globalAlpha = 1; ctx.fillStyle = color; ctx.beginPath(); ctx.moveTo(0, -size * 2.25); ctx.lineTo(-4, -size * 2.25 - 6); ctx.lineTo(4, -size * 2.25 - 6); ctx.closePath(); ctx.fill();
    }
    ctx.fillStyle = "#191c1830"; ctx.beginPath(); ctx.ellipse(1, size * .85, size * .8, size * .22, 0, 0, Math.PI * 2); ctx.fill();
    const direction = player?.team === 1 ? -1 : 1;
    ctx.strokeStyle = "#191c18"; ctx.lineWidth = Math.max(1.5, size * .16); ctx.lineCap = "round";
    ctx.beginPath(); ctx.moveTo(-size * .2, size * .25); ctx.lineTo(-size * .45, size * .85); ctx.moveTo(size * .2, size * .25); ctx.lineTo(size * .45, size * .85); ctx.stroke();
    ctx.fillStyle = color; ctx.strokeStyle = "#191c18"; ctx.lineWidth = 1;
    ctx.beginPath(); ctx.roundRect(-size * .48, -size * .45, size * .96, size * .85, size * .18); ctx.fill(); ctx.stroke();
    ctx.beginPath(); ctx.arc(0, -size * .65, size * .43, Math.PI, 0); ctx.lineTo(size * .5, -size * .55); ctx.lineTo(-size * .5, -size * .55); ctx.closePath(); ctx.fill(); ctx.stroke();
    ctx.fillStyle = "#191c18"; ctx.fillRect(direction > 0 ? size * .12 : -size * .3, -size * .55, size * .18, size * .12);
    ctx.lineWidth = Math.max(2, size * .22); ctx.beginPath(); ctx.moveTo(direction * size * .25, -size * .05); ctx.lineTo(direction * size * 1.05, -size * .55); ctx.stroke();
    ctx.restore();
    if (active || player?.id === app.playerId) {
      ctx.save(); ctx.font = `700 ${Math.max(7, Math.min(9, view.scale * .35))}px ${getComputedStyle(document.documentElement).getPropertyValue("--mono")}`;
      const label = player?.id === app.playerId ? "YOU" : String(player?.name || "UNIT").toUpperCase();
      const width = ctx.measureText(label).width + 10, labelY = y + size * 1.5;
      ctx.fillStyle = "#f8f6efeb"; ctx.fillRect(x - width / 2, labelY, width, 15); ctx.fillStyle = "#191c18"; ctx.textAlign = "center"; ctx.textBaseline = "middle"; ctx.fillText(label, x, labelY + 7.5); ctx.restore();
    }
  }
  function drawProjectile(point, color) {
    if (!point) return; const [x, y] = worldToScreen(point[0], point[1]);
    ctx.save(); ctx.shadowColor = color; ctx.shadowBlur = 14; ctx.fillStyle = "#fffef8"; ctx.strokeStyle = "#191c18"; ctx.lineWidth = 1.5;
    ctx.beginPath(); ctx.arc(x, y, Math.max(4, view.scale * .19), 0, Math.PI * 2); ctx.fill(); ctx.stroke(); ctx.restore();
  }
  function createExplosion(shot) {
    const point = shot.impact || shot.points?.at(-1); if (!point) return;
    app.explosions.push({ x: point[0], y: point[1], start: performance.now(), duration: 900 }); playSound("impact");
  }
  function drawExplosions(now) {
    app.explosions = app.explosions.filter(explosion => now - explosion.start < explosion.duration);
    app.explosions.forEach(explosion => {
      const progress = Math.max(0, (now - explosion.start) / explosion.duration), [x, y] = worldToScreen(explosion.x, explosion.y);
      ctx.save(); ctx.translate(x, y); ctx.globalAlpha = 1 - progress;
      const radius = (8 + progress * 35) * Math.min(1.5, view.scale / 15);
      ctx.fillStyle = progress < .35 ? "#d9ff43" : "#ff6b5f"; ctx.beginPath();
      for (let i = 0; i < 24; i++) { const angle = i / 24 * Math.PI * 2, r = i % 2 ? radius * .42 : radius * (1 - progress * .25); const px = Math.cos(angle) * r, py = Math.sin(angle) * r; if (!i) ctx.moveTo(px, py); else ctx.lineTo(px, py); }
      ctx.closePath(); ctx.fill(); ctx.strokeStyle = "#191c18"; ctx.lineWidth = 1.5; ctx.stroke();
      ctx.fillStyle = "#191c18"; ctx.beginPath(); ctx.arc(0, 0, Math.max(2, radius * .18), 0, Math.PI * 2); ctx.fill(); ctx.restore();
    });
  }
  function drawFrame(now) {
    if (!app.inGame) return;
    updateClock();
    if (view.width && app.state) {
      ctx.setTransform(view.dpr, 0, 0, view.dpr, 0, 0); ctx.clearRect(0, 0, view.width, view.height); drawGrid();
      ctx.drawImage(terrainCanvas, 0, 0, terrainCanvas.width, terrainCanvas.height, 0, 0, view.width, view.height);
      const serverTrails = Array.isArray(app.state.trails) ? app.state.trails : [];
      serverTrails.forEach(trail => { const player = app.state.players?.find(item => item.id === trail.player_id); drawPath(trail.points, playerColor(player), 1.4, [], .43); });
      app.localTrails.forEach(trail => {
        if (serverTrails.some(server => server.player_id === trail.player_id && server.points === trail.points)) return;
        const player = app.state.players?.find(item => item.id === trail.player_id); drawPath(trail.points, playerColor(player), 1.4, [], .43);
      });
      if (app.previewPoints.length && isMyTurn()) {
        drawPath(app.previewPoints, "#191c18", 4, [], .12); drawPath(app.previewPoints, "#191c18", 1.5, [5, 5], .85);
        const end = app.previewPoints.at(-1); if (end) { const p = worldToScreen(end[0], end[1]); ctx.strokeStyle = "#191c18"; ctx.lineWidth = 1; ctx.beginPath(); ctx.arc(p[0], p[1], 7, 0, Math.PI * 2); ctx.stroke(); }
      }
      let projectile = null, projectileColor = "#d9ff43";
      const animation = app.shotAnimation;
      if (animation) {
        const points = animation.shot.points || [], progress = Math.min(1, Math.max(0, (now - animation.localStart) / animation.duration));
        const player = app.state.players?.find(item => item.id === animation.shot.player_id); projectileColor = playerColor(player);
        const exact = progress * Math.max(0, points.length - 1), count = Math.floor(exact) + 1;
        drawPath(points, projectileColor, 2.4, [], .95, count);
        if (points.length) {
          const a = points[Math.min(Math.floor(exact), points.length - 1)], b = points[Math.min(Math.ceil(exact), points.length - 1)], mix = exact % 1;
          projectile = [Number(a[0]) + (Number(b[0]) - Number(a[0])) * mix, Number(a[1]) + (Number(b[1]) - Number(a[1])) * mix];
        }
        if (progress >= 1 && !animation.done) { animation.done = true; finalizeActiveShot(true); }
      }
      (app.state.soldiers || []).forEach(soldier => drawSoldier(soldier, now));
      if (projectile) drawProjectile(projectile, projectileColor);
      drawExplosions(now);
    }
    app.animationFrame = requestAnimationFrame(drawFrame);
  }

  function openHelp() {
    app.previousFocus = document.activeElement; ui.help.hidden = false; $(".help-modal", ui.help).focus();
  }
  function closeHelp() { ui.help.hidden = true; app.previousFocus?.focus?.(); }
  function bindEvents() {
    ui.name.addEventListener("input", () => { ui.nameCount.textContent = `${ui.name.value.length}/18`; showLandingError(); });
    ui.deployForm.addEventListener("submit", event => { event.preventDefault(); if (!app.busy) createGame(false); });
    ui.private.addEventListener("click", () => { if (!app.busy) createGame(true); });
    ui.join.addEventListener("click", () => { if (!app.busy) joinGame(); });
    ui.joinCode.addEventListener("keydown", event => { if (event.key === "Enter") { event.preventDefault(); joinGame(); } });
    ui.joinCode.addEventListener("input", () => { ui.joinCode.value = ui.joinCode.value.toUpperCase().replace(/\s/g, ""); showLandingError(); });
    $$("input[name='mode']").forEach(input => input.addEventListener("change", () => {
      $$(".mode-option").forEach(label => label.classList.toggle("selected", $("input", label).checked)); playSound("click");
    }));
    ui.fireForm.addEventListener("submit", event => { event.preventDefault(); fireShot(); });
    ui.preview.addEventListener("click", previewShot);
    ui.equation.addEventListener("input", () => { app.previewPoints = []; app.previewSignature = ""; showConsoleError(); });
    ui.angle.addEventListener("input", () => { app.previewPoints = []; app.previewSignature = ""; showConsoleError(); });
    $$("[data-expression]").forEach(button => button.addEventListener("click", () => {
      if (!isMyTurn()) return; ui.equation.value = button.dataset.expression; app.previewPoints = []; showConsoleError(); playSound("click"); ui.equation.focus();
    }));
    ui.addBots.addEventListener("click", () => hostAction("bots")); ui.start.addEventListener("click", () => hostAction("start"));
    ui.restart.addEventListener("click", () => hostAction("restart")); ui.winnerRestart.addEventListener("click", () => hostAction("restart"));
    $("#room-code-button").addEventListener("click", copyInvite);
    $("#leave-game").addEventListener("click", leaveGame);
    $("#brand-home").addEventListener("click", event => { event.preventDefault(); leaveGame(); });
    $("#winner-home").addEventListener("click", leaveGame);
    $$("[data-open-help]").forEach(button => button.addEventListener("click", openHelp));
    $$("[data-close-help]").forEach(button => button.addEventListener("click", closeHelp));
    ui.help.addEventListener("click", event => { if (event.target === ui.help) closeHelp(); });
    document.addEventListener("keydown", event => {
      if (event.key === "Escape" && !ui.help.hidden) closeHelp();
      if (event.key === "Tab" && !ui.help.hidden) {
        const focusable = $$("button, a, input, [tabindex='0']", ui.help).filter(element => !element.disabled && !element.hidden);
        const first = focusable[0], last = focusable.at(-1);
        if (event.shiftKey && document.activeElement === first) { event.preventDefault(); last?.focus(); }
        else if (!event.shiftKey && document.activeElement === last) { event.preventDefault(); first?.focus(); }
      }
    });
    $$(".sound-toggle").forEach(button => button.addEventListener("click", () => {
      app.sound = !app.sound; writeStorage("graphwar.sound", String(app.sound)); updateSoundButtons(); if (app.sound) { ensureAudio(); playSound("click"); }
    }));
    ui.canvas.addEventListener("pointermove", event => {
      const rect = ui.canvas.getBoundingClientRect(), point = screenToWorld(event.clientX - rect.left, event.clientY - rect.top);
      ui.coordinates.textContent = `x ${point[0] >= 0 ? "+" : ""}${point[0].toFixed(1)}  y ${point[1] >= 0 ? "+" : ""}${point[1].toFixed(1)}`;
    });
    window.addEventListener("resize", resizeCanvas);
    document.addEventListener("visibilitychange", () => { if (!document.hidden && app.inGame) pollState(); });
    window.addEventListener("beforeunload", closeStreams);
  }
  async function restoreOrInvite() {
    const params = new URLSearchParams(location.search), invite = params.get("join"), gameId = params.get("game");
    if (invite) {
      ui.joinCode.value = invite.toUpperCase(); ui.joinCode.scrollIntoView({ block: "center" });
      toast(`Invite loaded · enter a callsign to join ${invite.toUpperCase()}`);
    } else if (gameId) {
      const saved = sessionRead(`graphwar.player.${gameId}`);
      if (saved) {
        try {
          const state = await api(`${API}/games/${encodeURIComponent(gameId)}?player_id=${encodeURIComponent(saved)}`);
          app.playerId = saved; enterGame(state); return;
        } catch { /* Invalid or expired sessions return to the deployment desk. */ }
      }
      history.replaceState({}, "", location.pathname);
    }
  }
  async function checkHealth() {
    try { const health = await api(`${API}/health`); if (!health.ok) throw new Error(); ui.systemStatus.className = "system-status online"; ui.systemStatus.innerHTML = '<span class="status-dot"></span> SYSTEMS ONLINE'; }
    catch { ui.systemStatus.className = "system-status offline"; ui.systemStatus.innerHTML = '<span class="status-dot"></span> SERVER OFFLINE'; }
  }
  function init() {
    ui.name.value = readStorage("graphwar.name", ""); ui.nameCount.textContent = `${ui.name.value.length}/18`;
    updateSoundButtons(); bindEvents(); checkHealth(); restoreOrInvite();
    if ("ResizeObserver" in window) new ResizeObserver(() => { if (app.inGame) resizeCanvas(); }).observe(ui.canvasFrame);
  }
  init();
})();
