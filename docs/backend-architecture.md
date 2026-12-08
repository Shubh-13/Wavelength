# Backend architecture

One Go process. HTTP owns the saved question sets. Each game is an actor: a single goroutine applies every command in order, then sends each seat its own view. Go has no classes. The units below are packages, structs, and the two interfaces those structs talk through.

Update this file in the same change that adds a package, a command kind, a phase, or a new rule about what a seat is allowed to see. The pictures live in `docs/diagrams`. Edit `docs/diagrams/build.mjs` and run `node docs/diagrams/build.mjs` to redraw them. That needs Google Chrome, which the script uses to export the PNG the preview shows.

Handlers never mutate seats, phase, or scores. They build a `Command` and call `Room.Submit`. `Room.loop` is the only goroutine that reads or writes those fields. The hub mutex covers the room map. The catalog mutex covers the set list. Game state has no mutex because it has one writer.

## Packages and who depends on whom

Arrows are compile-time imports, and they point inward. `internal/room` imports `internal/score` and nothing else in this module, so a room cannot reach the JSON file or the websocket library. `internal/server` is the composition edge: it is the only package that knows both the catalog and the rooms. `cmd/server` wires them and then gets out of the way. Packages under `internal/` are invisible to other Go modules.

![Package dependencies. Arrows are compile-time imports.](diagrams/packages.png)

## Runtime call graph

A solid arrow is a direct call. A dashed arrow crosses an interface that the caller defined and the callee implements. `catalogSource`, inside package `server`, is the dashed `CopyQuestions` arrow: it turns `catalog.Question` (which has an id) into `room.Question` (left pole and right pole only). `wsClient` is the dashed `Conn.Send` arrow: the actor pushes frames through it and never imports the websocket package.

![Runtime call graph. Each box lists what that piece owns.](diagrams/runtime.png)

`CreateRoom` copies the questions three times on purpose. `Catalog.CopyQuestions` copies out of the catalog slice, the hub copies that into its own slice, and `newRoom` copies again into the actor. A later edit to the saved set cannot change a game that has already started. `TestUpdatingCatalogDoesNotChangeRoom` and `TestHubCopiesQuestions` lock that in.

| Box | Owns |
| --- | --- |
| `main.run` | Composition root. Opens the catalog, builds `Server`, calls `ListenAndServe`, shuts down on SIGINT or SIGTERM. |
| `http.Server` | Listener on `:8080` or `WAVELENGTH_ADDR`. Header 5s, read and write 10s, idle 60s, shutdown budget 10s. |
| `Server` | `Handler` and `withCORS`. Set routes. `GET /ws`. `readLoop`, `handle`, `command()`. Session stores the room and the seat. |
| `wsClient` | Implements `room.Conn`. Read loop on the request goroutine. Write loop with a 5s deadline. `Send` buffer of 8. A full buffer drops a frame. `close` is idempotent. |
| `Catalog` | Mutex around `[]Set`. `List`, `Get`, `CopyQuestions`, `Create`, `Update`, `Duplicate`, `Delete`. Deep copy on every read. Save failure rolls memory back. |
| `question-sets.json` | `saveLocked` writes a temp file, then `os.Rename`. Live rooms never read this file. |
| `Hub` | Map of code to `*Room`. Mutex covers the map only. `CreateRoom`, `JoinRoom`, `Dispatch`. Copies the question set. Holds the lock for the admin join. |
| `Room` actor | One goroutine, `loop`. `Submit` is request-reply. `apply*` writes phase and seats. `scoreRound`, then `viewFor`. Broadcasts one frame per seat. `clueGen` and `timerGen`. `Close` is `sync.Once`. |
| `score.Score` | Pure function. Absolute distance on `[0,1]`. Bands `0.04`, `0.10`, `0.18` award 4, 3, 2, and otherwise 0. Distance does not wrap. |

## How a call travels

Catalog writes are request-response HTTP. Room creation crosses the hub, then becomes the first command on a new actor. Later play skips the hub: the session already holds the room pointer, and `Submit` waits on a private reply channel until that actor has applied the command.

### Saving a question set

![Saving a question set, from the HTTP request to the renamed file.](diagrams/save-set.png)

`Create`, `Update`, and `Delete` change the in-memory slice and then save. If the save fails they put the previous slice back, so memory and disk stay aligned. `List` and `Get` return `cloneSet` copies, so a caller can edit the result without touching the catalog. `ErrNotFound` maps to HTTP 404 through `errors.Is`. Every other catalog error maps to 400.

### Creating a room

![Creating a room. The hub copies the questions, then the new actor seats the host.](diagrams/create-room.png)

The hub holds its mutex across that first `Submit`, and releases it before returning. `get` needs the same mutex, so a joiner cannot observe the room until the host seat exists. If the join fails, the hub deletes the code and calls `Close`. `JoinRoom` and `Dispatch` look the room up, drop the mutex, and then `Submit`. A 4-character code comes from `crypto/rand` over an alphabet that omits I, O, 0, and 1.

### A command from someone already seated

![A seated command. Submit waits until the actor has applied it and pushed a frame.](diagrams/seated-command.png)

`Submit` is a synchronous call on top of an asynchronous mailbox. The read goroutine, the actor, and the write goroutine are three different goroutines. A failed command does not broadcast. `handle` turns `Result.Err` into an error frame for that socket only. A full send buffer drops one snapshot. The next successful command sends a full view, so a drop is recoverable.

```go
func (r *Room) loop() {
    for {
        select {
        case <-r.quit:
            return
        case cmd := <-r.cmds:
            err, broadcast := r.apply(cmd)
            states := r.states()
            if err == nil && broadcast {
                r.broadcast(states)
            }
            cmd.resp <- Result{Err: err, States: states}
        }
    }
}
```

### The clue clock, and why a late timer is ignored

![The clue clock. A late timer is ignored when its generation no longer matches.](diagrams/clue-clock.png)

`clueGen` and `timerGen` are logical clocks. Each timer closure captures the generation it was armed with. `applyClueTimeout` does nothing when the generation changed, the phase left `clue`, or the room is paused. A submitted clue, an ended round, a disconnect, and `Close` all retire an in-flight timer without cancelling `time.AfterFunc`. The same pattern covers the 8 second psychic-disconnect timer, `KindTimeout`.

## Phase machine

Phase is a string on the actor, checked at the start of every client command. A command in the wrong phase returns `not allowed in this phase` and does not broadcast. `end_round` during clue scores the round immediately, with unlocked guesses at 0. On the last round that lands in `finished`. Otherwise it lands in `reveal`. `paused` sits beside the phase: the psychic disconnecting during clue or guessing sets it, stops the clue clock, and arms the 8 second promotion timer.

![Phase machine. The center column is a normal round. end_game leaves to the right. next_round and return_to_lobby come back to the left.](diagrams/phases.png)

| From | Event | To | What changes |
| --- | --- | --- | --- |
| lobby | `start_game` | clue | Admin, at least 2 players. Trial makes the host psychic. Totals zero. Target rolled. |
| clue | `submit_clue` | guessing | Psychic only. 1 to 80 runes. The clue cannot equal either pole. |
| clue | 2 minute timer | guessing | Applied only when the generation matches and the room is not paused. |
| clue | `end_round` | reveal or finished | `scoreRound`. Unlocked guesses score 0. Last round finishes the match. |
| clue | `end_game` | finished | `roundCancelled`. Needles, target, and clue cleared. Earlier totals stay. |
| guessing | every connected guesser locks | reveal or finished | `maybeAutoEnd`. Disconnected guessers do not block. Needs at least one guesser. |
| guessing | `end_round` | reveal or finished | Same scoring path as a natural end. |
| guessing | `end_game` | finished | Round cancelled. Totals from completed rounds stay. |
| reveal | `next_round` | clue | Next question. Psychic index rotates by one seat. |
| reveal | `end_game` | finished | This round already scored, so it is not marked cancelled. |
| reveal or finished | `return_to_lobby` | lobby | Totals, needles, target, and clue cleared. Questions and trial stay. |
| clue or guessing | psychic disconnects | same phase, paused | Clue clock stopped. 8 second timer armed. Other seats see paused. |
| paused | 8 second timer | same phase, new psychic | Next connected seat. Needles cleared. A clue clock restarts if still in clue. |
| paused | that psychic rejoins | unpaused | Clue clock rearmed when the phase is still clue. |

## Client messages become commands

`clientMsg` is the websocket JSON shape. `command()` is the boundary where that JSON becomes a `room.Command`. The room package does not parse client JSON. `create_room`, `join_room`, and `rejoin` have no session yet, so they go through the hub. Everything else requires `session.room` and becomes one `Submit`. Disconnect is not a client message. The `readLoop` defer submits `KindDisconnect` when the socket read ends.

| JSON type | Enters through | Kind | Actor method |
| --- | --- | --- | --- |
| `create_room` | `Hub.CreateRoom` | `KindJoin`, Admin | `applyJoin` |
| `join_room` | `Hub.JoinRoom` | `KindJoin` | `applyJoin` |
| `rejoin` | `Hub.Dispatch` | `KindRejoin` | `applyRejoin` |
| `set_round_count` | `Room.Submit` | `KindSetRoundCount` | `applyRoundCount` |
| `set_trial` | `Room.Submit` | `KindSetTrial` | `applyTrial` |
| `update_room_questions` | `Room.Submit` | `KindUpdateQuestions` | `applyUpdateQuestions` |
| `start_game` | `Room.Submit` | `KindStart` | `applyStart` |
| `submit_clue` | `Room.Submit` | `KindSubmitClue` | `applySubmitClue` |
| `set_needle` | `Room.Submit` | `KindSetNeedle` | `applySetNeedle` |
| `lock_guess` | `Room.Submit` | `KindLock` | `applyLock` |
| `end_round` | `Room.Submit` | `KindEndRound` | `applyEnd` |
| `end_game` | `Room.Submit` | `KindEndGame` | `applyEndGame` |
| `next_round` | `Room.Submit` | `KindNext` | `applyNext` |
| `return_to_lobby` | `Room.Submit` | `KindReturnLobby` | `applyReturn` |
| socket closed | `readLoop` defer | `KindDisconnect` | `applyDisconnect` |
| after 8s paused | `armTimer` | `KindTimeout` | `applyTimeout` |
| after 2m in clue | `armClueTimer` | `KindClueTimeout` | `applyClueTimeout` |
| tests only | `Room.Submit` | `KindSnapshot` | returns views, no broadcast |

## What each component owns

Ownership means the only code allowed to change that state, and the methods to start from. Unexported names such as `loop`, `applyJoin`, and `seat` are visible inside the package and invisible outside it. That is Go's access control.

### Process

`cmd/server/main.go` is the composition root. `main` calls `run` and exits fatal on error, so `run` can return errors with ordinary Go control flow. It reads two environment variables and owns no long-lived game state.

| Function | Responsibility |
| --- | --- |
| `run` | `catalog.Open`, `server.New(cat).Handler()`, listen, then SIGINT/SIGTERM or the server error, then `Shutdown` |
| `listenAddr` | `WAVELENGTH_ADDR`, default `:8080`. A bare port number gets a colon prefixed |
| `catalogPath` | `WAVELENGTH_DATA`, otherwise `data/question-sets.json` under the server module |
| `moduleRoot` | Walks upward until `go.mod` says `module wavelength/server` |

### Transport

`Server` holds the catalog pointer and the hub. `New` builds the hub with a `catalogSource` adapter. `Handler` registers method-and-path patterns and wraps the mux in `withCORS`. That wrapper is a small middleware: a function that takes an `http.Handler` and returns an `http.Handler`. OPTIONS ends at 204 before the route runs.

| Piece | Responsibility |
| --- | --- |
| `GET /api/sets` | `cat.List`. Body is a sets array |
| `POST /api/sets` | `decodeSet`, then `cat.Create` |
| `PUT /api/sets/{id}` | `cat.Update`. Question ids are reassigned |
| `POST /api/sets/{id}/duplicate` | New set id, new question ids, name suffixed with ` copy` |
| `DELETE /api/sets/{id}` | `cat.Delete`. 204 on success |
| `GET /ws` | `websocket.Accept` with the origin check off, 1 MiB read limit, then `readLoop` |
| `session` | Per connection: the room pointer and the seat id. Empty until create, join, or rejoin |
| `clientMsg.command` | Maps seated JSON onto `room.Command`. Pointer fields keep a missing value apart from zero |
| `onCreate` / `onJoin` / `onRejoin` | Reject a second room on the same socket. Join codes are uppercased |
| `catalogSource.CopyQuestions` | Implements `room.QuestionSource`. Drops catalog ids |
| `wsClient.Send` | Mutex, non-blocking enqueue, drop when the buffer of 8 is full or the client is closed |
| `wsClient.writeLoop` | Ranges the send channel. Each write has a 5s context. A write error closes the client |
| `wsClient.close` | A closed flag makes it idempotent. Closes the channel, then the socket |
| `normalizeCode` | Trim and uppercase. The hub uppercases again inside `get` |

`github.com/coder/websocket` v1.8.15 is the only third-party dependency. The module is `wavelength/server`, Go 1.27.4. There is no router framework, no database driver, and no global room map.

### Catalog

`Catalog` is a mutex, a file path, and a slice of sets. Every exported method locks, and the lock is held across the disk write. A slow disk stalls other catalog calls. That is a small-file tradeoff: the critical section stays simple, and catalog traffic is the host editing sets, not the guess path. Rooms never call back into the catalog after creation.

| Method | Responsibility |
| --- | --- |
| `Open` | Create the parent directory. A missing file becomes an empty catalog and is saved |
| `List` / `Get` | Deep copy via `cloneSet` |
| `CopyQuestions` | Copy of one set's questions for the hub. A missing id is an ordinary error, distinct from `ErrNotFound` |
| `Create` | Trim the name, reject a nil question list, append, save, roll the append back if save fails |
| `Update` | Replace name and questions. New question ids. Restore the previous set if save fails |
| `Duplicate` | New ids throughout, an independent slice, and the name plus ` copy` |
| `Delete` | Keep a copy of the slice, cut the set out, restore the copy if save fails |
| `saveLocked` | `MarshalIndent`, write `.question-sets-*.tmp` beside the target, close, `os.Rename` |
| `buildQuestions` | Trim both poles, reject an empty pole, assign a random hex id |
| `newID` | 16 bytes from `crypto/rand`, hex encoded |

`QuestionIn` is the write shape: left and right, no id. `Set` and `Question` are the stored shape, with ids. `ErrNotFound` is the one sentinel error.

### Hub

`Hub` is an in-memory registry. It allocates room codes, copies a question set into a new actor, and routes the first command for a code. It does not know phases, scores, or sockets beyond the `Conn` it passes through. `QuestionSource` lives in package `room`, next to the code that calls it. The catalog adapter implements it from the outside. That is the Go form of accepting interfaces and returning structs.

| Method | Responsibility |
| --- | --- |
| `NewHub` | Empty map plus the `QuestionSource` |
| `CreateRoom` | Copy questions, reject an empty set, lock, unique code, `newRoom`, `start`, insert, `Submit` the admin join, delete and `Close` on failure |
| `JoinRoom` | `get`, then `Submit` `KindJoin`. The lock is not held during `Submit` |
| `Dispatch` | `get`, then `Submit` the caller's command. Used for rejoin |
| `get` | Uppercase and trim the code, lock, return the room or nil |
| `uniqueCodeLocked` | Loop `randomCode` until the map misses. The caller holds the mutex |
| `randomCode` | 4 bytes from `crypto/rand`. Fallback code `WAVE` if the read fails |

### Room actor

`Room` fields are unexported. Outside the package the only mutators are `Submit` and `Close`. `start` launches `loop` before the room is inserted in the hub. `Close` uses `sync.Once` around closing `quit`, so timers and `Submit` notice shutdown exactly once. A client command broadcasts only when it returns a nil error. Disconnect, timeout, and clue-timeout choose the broadcast flag themselves, because a stale timer is a successful no-op and must not push a frame.

| Group | Methods | What they own |
| --- | --- | --- |
| Mailbox | `Submit`, `loop`, `apply`, `applyClient`, `Close` | Command queue, reply channel, quit. `Submit` waits on the context, quit, or the reply |
| Seating | `applyJoin`, `applyRejoin`, `applyDisconnect` | Up to 30 seats. Unique names, 1 to 24 runes. Rejoin swaps `Conn` and tells the old socket it connected elsewhere |
| Psychic loss | `applyTimeout`, `armTimer` | 8s after the psychic drops during clue or guessing, rotate to the next connected seat and clear needles |
| Lobby, admin | `applyRoundCount`, `applyTrial`, `applyUpdateQuestions`, `requireAdmin` | Lobby only. Round count is 1 through the question count. Trial is a bool |
| Match flow | `applyStart`, `applyNext`, `applyReturn`, `applyEnd`, `applyEndGame` | Start, advance, reset to the lobby, score the open round, or finish the match |
| Clue | `applySubmitClue`, `openClue`, `openGuessing`, `armClueTimer`, `applyClueTimeout`, `normalizeClue` | Psychic only. 1 to 80 runes. Clock is 2 minutes |
| Guessing | `applySetNeedle`, `applyLock`, `maybeAutoEnd`, `clearNeedles` | Needle clamped to 0..1. Lock requires a needle. All connected guessers locking calls `scoreRound` |
| Scoring | `scoreRound`, `rollTarget` | Points from `score.Score`. Trial round 1 does not add to totals. The last round goes to finished |
| Lookup | `seatByConn`, `seatByID`, `isPsychic`, `currentQuestion` | Identity inside the actor. The psychic is an index, not a copied seat |

`maybeAutoEnd` ignores the psychic and ignores disconnected guessers, and it requires at least one connected guesser. The host can end the round during clue, before any lock. A psychic disconnect does not by itself end the round. The host can still end it while the game is paused. `applyDisconnect` clears that seat's `Conn` before the broadcast, so the closing socket is skipped and every other seat still gets the new view.

### Per-seat views

`states` calls `viewFor` once per seat. `broadcast` sends a state frame only to seats whose `Conn` is still set. The JSON type is `state`, with a `view` object and a `private` object. `private` is null for everyone except the psychic during clue and guessing. Building the view inside the actor means the snapshot matches the state the command just produced.

| Field | Who receives it | Rule inside `viewFor` |
| --- | --- | --- |
| `questions` | Admin seat only | Guests get an empty slice. The host list stays editable in the lobby |
| `private.target` | Psychic, during clue and guessing | Omitted for guessers until reveal. This is the secrecy rule |
| `view.target` and `needles` | Every seat | Reveal and finished, and only when the round was not cancelled |
| `clue` | Every seat | Hidden in lobby and clue. `publicClue` returns it from guessing onward |
| `clueDeadline` | Every seat | Unix milliseconds during an unpaused clue. Cleared when the clock stops |
| `you.angle` | That seat | A guesser's own needle while guessing. The psychic's angle is always empty |
| `players` | Every seat | Name, connection, total, locked, round points. Never a needle angle |
| totals | Every seat | Running score. Trial round 1 is already excluded inside `scoreRound` |

`cloneFloat` and `cloneInt` copy optional values so a view cannot alias the seat's pointers. `Player` is a separate struct from `seat` and has no angle field, so a public payload cannot grow a needle by accident. `KindSnapshot` lets tests read `Result.States` without broadcasting. Production traffic never sends it.

### Score

`score.Score` is a pure function of two normalized angles. Distance is the absolute difference in unit space. The dial is a semicircle in the client, and the server does not wrap from the left pole around to the right pole. A distance that lands on a boundary takes the higher score.

| Distance | Constant | Points |
| --- | --- | --- |
| d ≤ 0.04 | `BandFour` | 4 |
| d ≤ 0.10 | `BandThree` | 3 |
| d ≤ 0.18 | `BandTwo` | 2 |
| otherwise | `PointsMiss` | 0 |

## Patterns in this code

Nothing here is a framework. Each row is a practice you can see by reading one function. The name is the one used in Go and in systems writing, so you can look it up.

| Pattern | Where | What to learn from it |
| --- | --- | --- |
| Actor, single writer | `Room.loop` | Share memory by communicating. Commands are values. The goroutine is the lock. A mutex on `Room` would hide a second writer. |
| Synchronous reply over a mailbox | `Room.Submit` | A private reply channel turns the actor into a function call that still serializes with every other command. Context cancels the wait. |
| Command | `Kind` and `Command` | One struct, many kinds, one `apply` switch. Transport stays in `clientMsg`. The actor's API is a closed set of kinds. |
| State machine | `phase` and `errBadPhase` | Every command names the phases it allows. An illegal move fails before it touches seats. |
| Consumer-defined interface | `QuestionSource`, `Conn` | The room package declares the two methods it needs. Catalog and `wsClient` implement them without `room` importing either. |
| Adapter | `catalogSource` | Translates one bounded context into another. Catalog ids stop at this function. The room stores poles only. |
| Composition root | `main.run` and `server.New` | Constructors take their dependencies. No package-level mutable game state, and no `init` function. |
| Middleware | `withCORS` | An `http.Handler` that wraps an `http.Handler`. The mux stays unaware of CORS. |
| Projection, read model | `viewFor` and `StateFrame` | The write model is `seat` and `Room`. The read model is `View` plus `Private`, rebuilt per recipient. Secrecy is a projection rule. |
| Defensive copy | `cloneSet`, the hub slice, `newRoom`, `cloneFloat` | A snapshot is a value. Later writes to the source cannot change a room that already started. |
| Generation clock | `timerGen`, `clueGen` | Timers are not cancelled. Each firing carries the generation it was armed with. Stale work becomes a no-op. Same idea as a fencing token. |
| Non-blocking outbound port | `Conn.Send` and `wsClient` | The comment on `Conn` says `Send` must not block the caller. The write loop is separate. Overflow drops. A slow client cannot stall the room. |
| Atomic file replace | `Catalog.saveLocked` | Write a temp file beside the target, close it, then rename. On Linux, rename in the same directory replaces the name atomically. |
| Rollback on failed persistence | `Create`, `Update`, `Delete` | Memory changes first, under the lock. The previous slice is restored if the rename fails. |
| Narrow lock scope | `Hub.mu` and `Catalog.mu` | `Hub.mu` covers map lookup and code allocation. Join and dispatch submit outside that lock. `Catalog.mu` covers the slice and the save together. |
| Graceful shutdown | `signal.Notify` and `Server.Shutdown` | The listen goroutine reports on a channel. The main goroutine stops accepting and waits up to 10s for handlers. |
| Idempotent shutdown | `sync.Once` in `Room.Close` | Closing `quit` twice would panic. `Once` makes `Close` safe from the hub's failure path. |
| Sentinel error | `catalog.ErrNotFound` | `errors.Is` lets the HTTP layer choose 404 without matching error strings. |
| Pure domain function | `score.Score` | No room, no clock, no I/O. The scoring rule can change without opening the actor. |
| Optional as a pointer | `angle`, `count`, `Private` | JSON null stays distinct from 0. A missing needle is rejected. A locked guess at angle 0 is legal. |

The tests are part of the design. They sit next to the package they exercise and construct a `Room` directly, with a fake `Conn` and a short clue limit so the real timers fire quickly. `KindSnapshot` is the seam for reading views. `server_test` drives the HTTP API and one websocket round through `httptest`, which is how the adapter and the actor stay honest together.

Package comments state the invariant, and the imports match them. Bounds are named constants: 30 seats, 24-rune names, 80-rune clues, an 8 second disconnect, a 2 minute clue, and 1 MiB bodies. Randomness that matters uses `crypto/rand`: set ids, seat ids, room codes, and the target angle. The actor's `rng` field exists so tests can pin `rollTarget`. There is no team model and no database. Durability is one JSON file. A process restart drops every live room and keeps every saved set.

## Where the locks are

Four concurrency mechanisms, each with a different job. When you trace a bug, start by asking which of these owns the data you are looking at.

| State | Guard | Who waits | Failure mode |
| --- | --- | --- | --- |
| Catalog sets and the JSON file | `sync.Mutex`, held during save | Other catalog HTTP calls | A save error rolls memory back |
| Hub room map | `sync.Mutex` | `CreateRoom` holds it through the admin join. `get` holds it only for the map read | A join waits until the host seat exists. The actor never takes this mutex |
| Phase, seats, scores, target, clue | The actor goroutine | `Submit` blocks on the reply channel, or on a full command buffer of 64 | `quit` returns room closed. A cancelled context returns `ctx.Err` |
| `wsClient` send queue | `sync.Mutex` plus a buffered channel | `writeLoop` blocks on the socket, not on the mutex | A full buffer drops one frame. `close` is safe from both loops |

While a game is running the process has one `ListenAndServe` goroutine, one actor per live room, and one read loop plus one write loop per websocket. Timers from `time.AfterFunc` only enqueue a command. They do not touch seats themselves.
