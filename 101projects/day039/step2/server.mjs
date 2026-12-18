// ブロック（段落）ごとの後勝ち（day39 ステップ2）。
// サーバーが届いた順に番号を振って当て、送り主も含めた全員に配り直す（順番はサーバーが決める）。
// プレゼンス（誰がどの段落の何文字目にいるか）は保存せず、ほかのタブへ流すだけ。
import { createServer } from "node:http";
import { readFile } from "node:fs/promises";
import { WebSocketServer } from "ws";

const PORT = Number(process.env.PORT ?? 8039);
const LAG_MS = Number(process.env.LAG_MS ?? 0);

let blocks = []; // [{ id, text }]
let seq = 0;
let dropped = 0; // 消えた段落への書き込み（捨てた数）

function apply(op) {
  const i = blocks.findIndex((b) => b.id === op.id);
  switch (op.type) {
    case "set":
      if (i < 0) return false;
      blocks[i].text = op.text; // 段落の中は後勝ち
      return true;
    case "insert": {
      // 前の段落が消えていたら末尾へ（ページの側も同じに置く）
      const prev = blocks.findIndex((b) => b.id === op.after);
      const at = op.after == null ? 0 : prev < 0 ? blocks.length : prev + 1;
      blocks.splice(at, 0, { id: op.id, text: op.text ?? "" });
      return true;
    }
    case "delete":
      if (i < 0) return false;
      blocks.splice(i, 1);
      return true;
  }
  return false;
}

const http = createServer(async (req, res) => {
  if (req.url === "/state") {
    res.setHeader("content-type", "application/json");
    res.end(JSON.stringify({ blocks, seq, dropped }));
    return;
  }
  if (req.url === "/reset" && req.method === "POST") {
    let body = "";
    for await (const chunk of req) body += chunk;
    blocks = (body ? JSON.parse(body) : [""]).map((text, i) => ({ id: `b${i + 1}`, text }));
    seq = 0;
    dropped = 0;
    nextName = 0;
    for (const c of wss.clients) c.close();
    res.end("ok");
    return;
  }
  res.setHeader("content-type", "text/html; charset=utf-8");
  res.end(await readFile(new URL("./index.html", import.meta.url)));
});

const wss = new WebSocketServer({ server: http });
let nextName = 0;
const send = (c, msg) => setTimeout(() => c.readyState === 1 && c.send(msg), LAG_MS);

wss.on("connection", (ws) => {
  ws.name = String.fromCharCode(65 + (nextName++ % 26)); // A, B, C…
  ws.send(JSON.stringify({ type: "init", blocks, you: ws.name }));
  ws.on("message", (raw) => {
    const msg = JSON.parse(raw);
    if (msg.type === "presence") {
      const out = JSON.stringify({ ...msg, from: ws.name });
      for (const c of wss.clients) if (c !== ws) send(c, out);
      return;
    }
    if (!apply(msg)) dropped++;
    const out = JSON.stringify({ type: "op", seq: ++seq, from: ws.name, op: msg });
    for (const c of wss.clients) send(c, out); // 送り主にも返す
  });
  ws.on("close", () => {
    const out = JSON.stringify({ type: "presence", from: ws.name, block: null });
    for (const c of wss.clients) send(c, out);
  });
});

http.listen(PORT, () => console.log(`http://localhost:${PORT} (LAG_MS=${LAG_MS})`));
