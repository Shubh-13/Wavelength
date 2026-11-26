# Wavelength

Office icebreaker. One player sees a hidden target on a spectrum and says a clue on the call. Everyone else places their own needle. Scores are individual.

The Go server is the authority for the room. The Vue app is the dial, the question sets, and the leaderboard.

## Start

You need Go and Node.js (Node 22.18+ or 24.12+).

In one terminal:

```bash
cd server
go run ./cmd/server
```

The server listens on `http://localhost:8080`. Question sets are stored in `server/data/question-sets.json`.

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

That covers scoring, saving a question set, the room state machine, and a two-player WebSocket round.

Client typecheck and production build:

```bash
cd client
npm run build
```

Screens, in the browser, with both processes running:

1. Open Question sets. Create a set, add two pole pairs, save, and reload the page. The set should still be there.
2. Host a room from that set. Join from a second browser session with a different name.
3. In the lobby, both names show, the leaderboard is on the right, and the host can start.
4. During guessing, the Psychic sees the colored wedges and cannot lock a needle. The other player sees who the Psychic is, not the wedges. Dragging moves only that player's needle.
5. After lock, or after the host ends the round, the reveal shows the wedges, every needle, and that round's points. The leaderboard updates.
6. The host can start the next round. After the last round, the match is over, and only the host can return to the lobby.
