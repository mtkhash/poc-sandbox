// 偽の Pwned Passwords（day31 ステップ3）。届いたリクエスト（パス・ヘッダー・本文の長さ）をそのまま出し、MODE で応答を変える。
//   MODE=down … 503 を返す / MODE=slow … 10秒待ってから返す / それ以外 … 空の 200（どれにも当たらない）
import { createServer } from "node:http";

const mode = process.env.MODE ?? "ok";
createServer((req, res) => {
  let len = 0;
  req.on("data", (c) => (len += c.length));
  req.on("end", () => {
    console.log(JSON.stringify({ method: req.method, url: req.url, headers: req.headers, bodyBytes: len }));
    if (mode === "down") return res.writeHead(503).end();
    if (mode === "slow") return setTimeout(() => res.writeHead(200).end(), 10_000);
    res.writeHead(200, { "content-type": "text/plain" }).end("");
  });
}).listen(8080);
