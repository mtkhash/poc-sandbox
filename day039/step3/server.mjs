// Yjs の更新を中継するサーバー（day39 ステップ3）。
// サーバーも Y.Doc を持ち、届いた更新（バイト列）を当ててから、ほかのタブへそのまま流す。
// 中身を混ぜる判断はしない。どの順に当てても同じ結果になるのは CRDT の側の仕事。
// 1バイト目で種類を分ける: 0=文書の更新、1=awareness（プレゼンス）。LAG_MS で配る前に待つ。
import { createServer } from "node:http";
import { readFile } from "node:fs/promises";
import { WebSocketServer } from "ws";
import * as esbuild from "esbuild";
import * as Y from "yjs";

const PORT = Number(process.env.PORT ?? 8039);
const LAG_MS = Number(process.env.LAG_MS ?? 0);
const DOC = 0;
const AWARENESS = 1;

const bundle = (
  await esbuild.build({
    entryPoints: [new URL("./client.js", import.meta.url).pathname],
    bundle: true,
    format: "esm",
    write: false,
  })
).outputFiles[0].text;

let doc = new Y.Doc();
let received = { updates: 0, bytes: 0 };

function reset(text) {
  doc = new Y.Doc();
  doc.getText("memo").insert(0, text);
  received = { updates: 0, bytes: 0 };
}
reset("");

const http = createServer(async (req, res) => {
  if (req.url === "/state") {
    res.setHeader("content-type", "application/json");
    res.end(JSON.stringify({ text: doc.getText("memo").toString(), ...received }));
    return;
  }
  if (req.url === "/reset" && req.method === "POST") {
    let body = "";
    for await (const chunk of req) body += chunk;
    reset(body);
    for (const c of wss.clients) c.close();
    res.end("ok");
    return;
  }
  if (req.url === "/client.js") {
    res.setHeader("content-type", "text/javascript");
    res.end(bundle);
    return;
  }
  res.setHeader("content-type", "text/html; charset=utf-8");
  res.end(await readFile(new URL("./index.html", import.meta.url)));
});

const wss = new WebSocketServer({ server: http });
const frame = (type, payload) => Buffer.concat([Buffer.from([type]), payload]);

wss.on("connection", (ws) => {
  // 初めの同期: サーバーが持つ全体の状態を1つの更新にして渡す
  ws.send(frame(DOC, Buffer.from(Y.encodeStateAsUpdate(doc))));
  ws.on("message", (data) => {
    const buf = Buffer.from(data);
    if (buf[0] === DOC) {
      Y.applyUpdate(doc, buf.subarray(1));
      received.updates++;
      received.bytes += buf.length - 1;
    }
    setTimeout(() => {
      for (const c of wss.clients) if (c !== ws && c.readyState === 1) c.send(buf);
    }, LAG_MS);
  });
});

http.listen(PORT, () => console.log(`http://localhost:${PORT} (LAG_MS=${LAG_MS})`));
