import { spawnSync } from "node:child_process";
import { mkdirSync, unlinkSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const dir = dirname(fileURLToPath(import.meta.url));
const font = "Liberation Sans, DejaVu Sans, sans-serif";

function esc(value) {
  return String(value)
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;");
}

function flow({ width, height, boxes, edges }) {
  const labels = edges.filter((edge) => edge.label);
  const body = [
    `<rect width="${width}" height="${height}" fill="#f6f3ec"/>`,
    `<defs>
      <marker id="arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse">
        <path d="M 0 1.2 L 9 5 L 0 8.8 z" fill="#6f675c"/>
      </marker>
    </defs>`,
  ];
  for (const edge of edges) {
    body.push(
      `<path d="${edge.d}" fill="none" stroke="#6f675c" stroke-width="1.5" ${
        edge.dashed ? 'stroke-dasharray="5 4"' : ""
      } marker-end="url(#arrow)"/>`,
    );
  }
  for (const edge of labels) {
    const widthPx = edge.label.length * 6.3 + 10;
    body.push(
      `<rect x="${edge.lx - 4}" y="${edge.ly - 12}" width="${widthPx}" height="16" fill="#f6f3ec"/>`,
      `<text x="${edge.lx}" y="${edge.ly}" font-family="${font}" font-size="12" fill="#3f3a34">${esc(edge.label)}</text>`,
    );
  }
  for (const box of boxes) {
    body.push(
      `<rect x="${box.x}" y="${box.y}" width="${box.w}" height="${box.h}" rx="8" fill="#fffdf9" stroke="${
        box.emphasis ? "#2f6f62" : "#e3dcd0"
      }" stroke-width="${box.emphasis ? 1.75 : 1}"/>`,
    );
    if (box.emphasis) {
      body.push(
        `<rect x="${box.x + 1}" y="${box.y + 10}" width="3" height="${box.h - 20}" rx="1.5" fill="#2f6f62"/>`,
      );
    }
    const textX = box.x + (box.emphasis ? 16 : 12);
    body.push(
      `<text x="${textX}" y="${box.y + 22}" font-family="${font}" font-size="14" font-weight="700" fill="#1c1915">${esc(box.title)}</text>`,
    );
    box.lines.forEach((line, index) => {
      body.push(
        `<text x="${textX}" y="${box.y + 42 + index * 16}" font-family="${font}" font-size="12" fill="#5e584e">${esc(line)}</text>`,
      );
    });
  }
  return svg(width, height, body.join("\n"));
}

function sequence({ actors, rows, width = 880 }) {
  const col = width / actors.length;
  const boxW = Math.min(168, col - 28);
  const boxH = 44;
  const top = 18;
  const rowH = 48;
  const origin = top + boxH + 16;
  const height = origin + rows.length * rowH + 20;
  const centers = actors.map((_, index) => col * index + col / 2);
  const body = [`<rect width="${width}" height="${height}" fill="#f6f3ec"/>`];
  body.push(`<defs>
      <marker id="arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse">
        <path d="M 0 1.2 L 9 5 L 0 8.8 z" fill="#6f675c"/>
      </marker>
    </defs>`);
  const yOf = (index) => origin + index * rowH + 18;
  actors.forEach((actor, index) => {
    const x = centers[index] - boxW / 2;
    body.push(
      `<rect x="${x}" y="${top}" width="${boxW}" height="${boxH}" rx="8" fill="#fffdf9" stroke="#e3dcd0"/>`,
      `<text x="${centers[index]}" y="${top + 27}" text-anchor="middle" font-family="${font}" font-size="13" font-weight="700" fill="#1c1915">${esc(actor)}</text>`,
      `<line x1="${centers[index]}" y1="${top + boxH}" x2="${centers[index]}" y2="${height - 16}" stroke="#d5cec3" stroke-dasharray="3 4"/>`,
    );
  });
  rows.forEach((row, index) => {
    const y = yOf(index);
    const from = centers[actors.indexOf(row.from)];
    const to = centers[actors.indexOf(row.to)];
    const reply = row.reply ? 'stroke-dasharray="5 4"' : "";
    if (row.from === row.to) {
      const x = from;
      const labelW = row.label.length * 6.3 + 8;
      const goLeft = x + 48 + labelW > width - 8;
      const dir = goLeft ? -1 : 1;
      body.push(
        `<path d="M ${x} ${y - 10} L ${x + 36 * dir} ${y - 10} L ${x + 36 * dir} ${y + 10} L ${x + 6 * dir} ${y + 10}" fill="none" stroke="#6f675c" stroke-width="1.5" ${reply} marker-end="url(#arrow)"/>`,
      );
      const labelX = goLeft ? x - 48 - labelW : x + 44;
      body.push(
        `<rect x="${labelX - 2}" y="${y - 8}" width="${labelW}" height="16" fill="#f6f3ec"/>`,
        `<text x="${labelX}" y="${y + 4}" font-family="${font}" font-size="12" fill="#3f3a34">${esc(row.label)}</text>`,
      );
      return;
    }
    const direction = to > from ? 1 : -1;
    const end = to - direction * 6;
    body.push(
      `<path d="M ${from} ${y} L ${end} ${y}" fill="none" stroke="#6f675c" stroke-width="1.5" ${reply} marker-end="url(#arrow)"/>`,
    );
    const mid = (from + to) / 2;
    const labelW = row.label.length * 6.3 + 8;
    body.push(
      `<rect x="${mid - labelW / 2}" y="${y - 18}" width="${labelW}" height="16" fill="#f6f3ec"/>`,
      `<text x="${mid}" y="${y - 6}" text-anchor="middle" font-family="${font}" font-size="12" fill="#3f3a34">${esc(row.label)}</text>`,
    );
  });
  return svg(width, height, body.join("\n"));
}

function svg(width, height, body) {
  return `<?xml version="1.0" encoding="UTF-8"?>
<svg xmlns="http://www.w3.org/2000/svg" width="${width}" height="${height}" viewBox="0 0 ${width} ${height}">
${body}
</svg>
`;
}

const diagrams = {
  packages: flow({
    width: 1124,
    height: 300,
    boxes: [
      {
        x: 24,
        y: 36,
        w: 190,
        h: 100,
        title: "cmd/server",
        lines: ["main and run", "Signals, env, wiring", "No game rules"],
      },
      {
        x: 292,
        y: 24,
        w: 220,
        h: 124,
        title: "internal/server",
        lines: ["HTTP and websocket", "JSON in, commands out", "Only package that sees", "both catalog and rooms"],
        emphasis: true,
      },
      {
        x: 590,
        y: 24,
        w: 210,
        h: 124,
        title: "internal/room",
        lines: ["Hub, actor, views", "Defines the two interfaces", "Imports score only"],
        emphasis: true,
      },
      {
        x: 940,
        y: 44,
        w: 160,
        h: 84,
        title: "internal/score",
        lines: ["Score(guess, target)", "Pure function"],
      },
      {
        x: 292,
        y: 196,
        w: 220,
        h: 80,
        title: "internal/catalog",
        lines: ["JSON file of sets", "Never sees a room"],
      },
    ],
    edges: [
      { d: "M 214 86 L 286 86", label: "server.New", lx: 218, ly: 78 },
      { d: "M 512 86 L 584 86", label: "Hub, Submit", lx: 520, ly: 78 },
      { d: "M 800 86 L 934 86", label: "score.Score", lx: 836, ly: 78 },
      { d: "M 119 136 L 119 236 L 286 236", label: "catalog.Open", lx: 128, ly: 188 },
      { d: "M 402 148 L 402 190", label: "CRUD", lx: 410, ly: 176 },
    ],
  }),
  runtime: flow({
    width: 1280,
    height: 740,
    boxes: [
      {
        x: 16,
        y: 24,
        w: 200,
        h: 132,
        title: "main.run",
        lines: ["Composition root", "Opens the catalog", "Builds Server", "ListenAndServe", "Shutdown on SIGINT"],
      },
      {
        x: 370,
        y: 24,
        w: 210,
        h: 132,
        title: "http.Server",
        lines: ["stdlib listener", ":8080 or WAVELENGTH_ADDR", "Header 5s, body 10s", "Idle 60s", "Shutdown budget 10s"],
      },
      {
        x: 690,
        y: 16,
        w: 260,
        h: 160,
        title: "Server",
        lines: [
          "Handler and withCORS",
          "Routes under /api/sets",
          "GET /ws accept",
          "readLoop and handle",
          "command() maps JSON to Kind",
          "session stores room and seat",
        ],
        emphasis: true,
      },
      {
        x: 1064,
        y: 16,
        w: 200,
        h: 168,
        title: "wsClient",
        lines: [
          "Implements room.Conn",
          "readLoop on the request",
          "writeLoop, 5s deadline",
          "Send buffer of 8",
          "Full buffer drops a frame",
          "close is idempotent",
        ],
      },
      {
        x: 16,
        y: 290,
        w: 240,
        h: 176,
        title: "Catalog",
        lines: [
          "Mutex around []Set",
          "List, Get, CopyQuestions",
          "Create, Update, Duplicate",
          "Delete",
          "Deep copy on every read",
          "Save failure rolls memory back",
        ],
      },
      {
        x: 400,
        y: 320,
        w: 200,
        h: 116,
        title: "question-sets.json",
        lines: ["saveLocked", "Temp file, then os.Rename", "Live rooms never read it"],
      },
      {
        x: 695,
        y: 270,
        w: 250,
        h: 160,
        title: "Hub",
        lines: [
          "Map of code to *Room",
          "Mutex covers the map only",
          "CreateRoom, JoinRoom, Dispatch",
          "Copies the question set",
          "Lock held for the admin join",
        ],
      },
      {
        x: 680,
        y: 510,
        w: 280,
        h: 188,
        title: "Room actor",
        lines: [
          "One goroutine: loop",
          "Submit is request-reply",
          "apply* writes phase and seats",
          "scoreRound, then viewFor",
          "broadcasts one frame per seat",
          "clueGen and timerGen",
          "Close is sync.Once",
        ],
        emphasis: true,
      },
      {
        x: 1064,
        y: 530,
        w: 200,
        h: 150,
        title: "score.Score",
        lines: ["Pure function, no state", "Distance on 0 to 1", "Bands 0.04, 0.10, 0.18", "Points 4, 3, 2, 0", "Distance does not wrap"],
      },
    ],
    edges: [
      { d: "M 216 90 L 364 90", label: "ListenAndServe", lx: 232, ly: 80 },
      { d: "M 580 90 L 684 90", label: "Handler()", lx: 600, ly: 80 },
      { d: "M 950 100 L 1058 100", label: "Accept, readLoop", lx: 956, ly: 90 },
      { d: "M 116 156 L 116 284", label: "Open", lx: 124, ly: 230 },
      { d: "M 740 176 L 740 230 L 300 230 L 300 360 L 256 360", label: "CRUD", lx: 430, ly: 220 },
      { d: "M 256 390 L 394 390", label: "saveLocked", lx: 286, ly: 378 },
      { d: "M 820 176 L 820 264", label: "create / join / dispatch", lx: 828, ly: 226 },
      { d: "M 695 390 L 620 390 L 620 490 L 136 490 L 136 466", label: "CopyQuestions", lx: 250, ly: 480, dashed: true },
      { d: "M 820 430 L 820 504", label: "newRoom, start, Submit", lx: 828, ly: 476 },
      { d: "M 960 600 L 1058 600", label: "Score", lx: 988, ly: 590 },
      { d: "M 960 560 L 990 560 L 990 220 L 1164 220 L 1164 184", label: "Conn.Send", lx: 1040, ly: 210, dashed: true },
    ],
  }),
  phases: flow({
    width: 780,
    height: 520,
    boxes: [
      {
        x: 210,
        y: 20,
        w: 250,
        h: 88,
        title: "lobby",
        lines: ["Host sets rounds, trial, questions", "Target is empty", "Question list is admin-only"],
      },
      {
        x: 210,
        y: 148,
        w: 250,
        h: 88,
        title: "clue",
        lines: ["Psychic sees private target", "Clue text is still hidden", "Clock is 2 minutes"],
        emphasis: true,
      },
      {
        x: 210,
        y: 276,
        w: 250,
        h: 88,
        title: "guessing",
        lines: ["Clue is public", "Guessers set a needle and lock", "Psychic cannot guess"],
        emphasis: true,
      },
      {
        x: 210,
        y: 404,
        w: 250,
        h: 88,
        title: "reveal",
        lines: ["Target and needles are public", "Points already applied", "Trial round 1 is excluded"],
      },
      {
        x: 530,
        y: 404,
        w: 220,
        h: 88,
        title: "finished",
        lines: ["Match is over", "Completed totals stay", "Host may return to lobby"],
      },
    ],
    edges: [
      { d: "M 335 108 L 335 142", label: "start_game", lx: 344, ly: 132 },
      { d: "M 335 236 L 335 270", label: "submit_clue or 2m", lx: 344, ly: 260 },
      { d: "M 335 364 L 335 398", label: "all lock or end_round", lx: 344, ly: 388 },
      { d: "M 460 448 L 524 448", label: "end_game", lx: 468, ly: 440 },
      { d: "M 460 192 L 690 192 L 690 388 L 640 388 L 640 404", label: "end_game", lx: 500, ly: 184 },
      { d: "M 460 320 L 690 320", label: "", lx: 0, ly: 0 },
      { d: "M 210 448 L 168 448 L 168 192 L 210 192", label: "next_round", lx: 28, ly: 324 },
      { d: "M 640 492 L 640 508 L 80 508 L 80 64 L 210 64", label: "return_to_lobby", lx: 250, ly: 502 },
    ],
  }),
  "save-set": sequence({
    actors: ["HTTP client", "Server", "Catalog", "JSON file"],
    rows: [
      { from: "HTTP client", to: "Server", label: "POST /api/sets" },
      { from: "Server", to: "Server", label: "decodeSet, cap the body at 1 MiB" },
      { from: "Server", to: "Catalog", label: "Create name and questions" },
      { from: "Catalog", to: "Catalog", label: "validate, assign ids, append" },
      { from: "Catalog", to: "JSON file", label: "write a temp file, then rename" },
      { from: "JSON file", to: "Catalog", label: "rename result", reply: true },
      { from: "Catalog", to: "Server", label: "cloned Set, or roll back", reply: true },
      { from: "Server", to: "HTTP client", label: "200 JSON, or 400 or 404", reply: true },
    ],
  }),
  "create-room": sequence({
    actors: ["Browser", "readLoop", "Hub", "Catalog", "Room actor"],
    width: 980,
    rows: [
      { from: "Browser", to: "readLoop", label: "create_room with name and setId" },
      { from: "readLoop", to: "Hub", label: "CreateRoom" },
      { from: "Hub", to: "Catalog", label: "CopyQuestions" },
      { from: "Catalog", to: "Hub", label: "copied questions", reply: true },
      { from: "Hub", to: "Room actor", label: "newRoom and start" },
      { from: "Hub", to: "Room actor", label: "Submit KindJoin as admin" },
      { from: "Room actor", to: "Room actor", label: "applyJoin and build views" },
      { from: "Room actor", to: "Browser", label: "StateFrame for the host" },
      { from: "Room actor", to: "Hub", label: "Result with seat id", reply: true },
      { from: "Hub", to: "readLoop", label: "room and Result", reply: true },
      { from: "readLoop", to: "readLoop", label: "store session room and seat" },
    ],
  }),
  "seated-command": sequence({
    actors: ["Browser", "readLoop", "Room loop", "writeLoop"],
    rows: [
      { from: "Browser", to: "readLoop", label: "set_needle with an angle" },
      { from: "readLoop", to: "readLoop", label: "map JSON to KindSetNeedle" },
      { from: "readLoop", to: "Room loop", label: "Submit and wait for the reply" },
      { from: "Room loop", to: "Room loop", label: "applySetNeedle and clamp the angle" },
      { from: "Room loop", to: "Room loop", label: "viewFor every seat" },
      { from: "Room loop", to: "writeLoop", label: "Conn.Send StateFrame" },
      { from: "writeLoop", to: "Browser", label: "websocket text, 5s deadline" },
      { from: "Room loop", to: "readLoop", label: "Result with no error", reply: true },
    ],
  }),
  "clue-clock": sequence({
    actors: ["Room actor", "timer", "Every Conn"],
    rows: [
      { from: "Room actor", to: "Room actor", label: "openClue and increment clueGen" },
      { from: "Room actor", to: "timer", label: "fire in 2 minutes with this generation" },
      { from: "timer", to: "Room actor", label: "KindClueTimeout" },
      { from: "Room actor", to: "Room actor", label: "apply only if the generation still matches" },
      { from: "Room actor", to: "Room actor", label: "openGuessing and increment clueGen" },
      { from: "Room actor", to: "Every Conn", label: "StateFrame, deadline cleared" },
    ],
  }),
};

mkdirSync(dir, { recursive: true });
for (const [name, markup] of Object.entries(diagrams)) {
  const svgPath = join(dir, `${name}.svg`);
  writeFileSync(svgPath, markup);
  const match = markup.match(/width="(\d+)" height="(\d+)"/);
  const width = Number(match[1]);
  const height = Number(match[2]);
  const htmlPath = join(dir, `.${name}.html`);
  writeFileSync(
    htmlPath,
    `<!doctype html><meta charset="utf-8"><style>html,body{margin:0;width:${width}px;height:${height}px;overflow:hidden;background:#f6f3ec}</style>${markup}`,
  );
  const pngPath = join(dir, `${name}.png`);
  const result = spawnSync(
    "google-chrome",
    [
      "--headless=new",
      "--disable-gpu",
      "--no-sandbox",
      "--hide-scrollbars",
      "--force-device-scale-factor=2",
      `--window-size=${width},${height}`,
      `--screenshot=${pngPath}`,
      htmlPath,
    ],
    { stdio: "inherit" },
  );
  unlinkSync(htmlPath);
  if (result.status !== 0) {
    process.exit(result.status ?? 1);
  }
}
