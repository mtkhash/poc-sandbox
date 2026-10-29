// 素朴な後勝ちのメモ帳（day39 ステップ1）。
// サーバーは全文を1つだけ持ち、届いた全文で上書きして、ほかのタブへ配る。
// LAG_MS を付けると、配る前に待つ（遠い回線のまね）。
import { createServer } from "node:http";
import { readFile } from "node:fs/promises";
import { WebSocketServer } from "ws";

const PORT = Number(process.env.PORT ?? 8039);
const LAG_MS = Number(process.env.LAG_MS ?? 0);

let text = "";
let writes = 0;

const http = createServer(async (req, res) => {
  if (req.url === "/state") {
    res.setHeader("content-type", "application/json");
    res.end(JSON.stringify({ text, writes }));
    return;
  }
  if (req.url === "/reset" && req.method === "POST") {
    text = "";
    writes = 0;
    res.end("ok");
    return;
  }
  res.setHeader("content-type", "text/html; charset=utf-8");
  res.end(await readFile(new URL("./index.html", import.meta.url)));
});

const wss = new WebSocketServer({ server: http });
wss.on("connection", (ws) => {
  ws.send(JSON.stringify({ text }));
  ws.on("message", (raw) => {
    const msg = JSON.parse(raw);
    text = msg.text; // 後勝ち: 前の中身を見ずに上書きする
    writes++;
    const out = JSON.stringify({ text });
    setTimeout(() => {
      for (const c of wss.clients) if (c !== ws && c.readyState === 1) c.send(out);
    }, LAG_MS);
  });
});

http.listen(PORT, () => console.log(`http://localhost:${PORT} (LAG_MS=${LAG_MS})`));
