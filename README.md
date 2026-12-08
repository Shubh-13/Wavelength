# Wavelength

A multiplayer guessing game. One player, the Psychic, sees a hidden target on a spectrum and types a clue. Everyone else places a needle where they think that clue falls.

## Start

You need Go and Node.js (Node 22.18+ or 24.12+).

In one terminal:

```bash
cd server
go run ./cmd/server
```

The server listens on `http://localhost:8080`. Question sets are stored in `server/data/question-sets.json`. Set `WAVELENGTH_ADDR` to change the listen address, or `WAVELENGTH_DATA` to use a different catalog file.

In a second terminal:

```bash
cd client
npm install
npm run dev
```

Open `http://127.0.0.1:5173/`. The dev server proxies `/api` and `/ws` to the Go server, so the server has to be running first.

## Test

Game rules and the live room:

```bash
cd server
go test ./...
```

Client typecheck and production build:

```bash
cd client
npm run build
```

Screens, in the browser, with both processes running:

1. Open Question sets. Create a set, add two pole pairs, save, and reload the page. The set should still be there.
2. Host a room from that set. Join from a second browser session with a different name.
3. In the lobby, both names show, the leaderboard is on the right, and the host can start.
4. The Psychic sees the colored wedges and has two minutes to type a clue and press Enter. Everyone else sees who the Psychic is, not the wedges.
5. After the clue is sent, or after the two minutes run out, the other players drag a needle and lock it. The host can end the round early, even before a clue is sent. There is no timer on guessing.
6. The reveal shows the clue, the wedges, every needle, and that round's points. The leaderboard updates.
7. The host can start the next round. After the last round, the match is over, and only the host can return to the lobby.
8. The host can also end the game early after confirming. Any unfinished round is discarded, while scores from completed rounds remain on the leaderboard.

## Architecture

How the Go server is put together, including the room actor and the call graph: [docs/backend-architecture.md](docs/backend-architecture.md).

Update that file in the same change when you add a command, a phase, or a rule about what a player's view is allowed to contain. Redraw the pictures with `node docs/diagrams/build.mjs`. The root README stays the runbook. Design notes live under `docs/` so a later client or deploy note can sit beside this one.
