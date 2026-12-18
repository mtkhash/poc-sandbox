// day28 ステップ4: 偽の Claude API。遅い・落ちた時に Go がどうするかを、本物を呼ばずに確かめる。
// MODE=slow DELAY_MS=15000 node day028/fake-claude.mjs   … 答えを遅らせる
// MODE=status STATUS=529 node day028/fake-claude.mjs      … 529（混んでいる）・500・429 などを返す
// MODE=ok node day028/fake-claude.mjs                     … すぐ ok の判定を返す
// Go は AI_BASE_URL=http://host.docker.internal:8199 で向ける。来たリクエストを1行ずつ出す（やり直しの回数が見える）
import { createServer } from "node:http";

const mode = process.env.MODE ?? "ok";
const delay = Number(process.env.DELAY_MS ?? 15000);
const status = Number(process.env.STATUS ?? 529);
const t0 = Date.now();
let n = 0;

const message = (text) => ({
  id: "msg_fake", type: "message", role: "assistant", model: "fake",
  content: [{ type: "text", text }], stop_reason: "end_turn", stop_sequence: null,
  usage: { input_tokens: 0, output_tokens: 0 },
});

createServer((req, res) => {
  n++;
  const at = ((Date.now() - t0) / 1000).toFixed(2);
  console.log(`#${n} ${at}s ${req.method} ${req.url} retry-count=${req.headers["x-stainless-retry-count"] ?? "-"}`);
  req.resume();
  const ok = () => {
    if (res.destroyed) return;
    res.writeHead(200, { "content-type": "application/json" });
    res.end(JSON.stringify(message(JSON.stringify({ verdict: "ok", categories: [], reason: "偽の判定" }))));
  };
  if (mode === "slow") return setTimeout(ok, delay);
  if (mode === "status") {
    const type = { 429: "rate_limit_error", 529: "overloaded_error" }[status] ?? "api_error";
    res.writeHead(status, { "content-type": "application/json" });
    return res.end(JSON.stringify({ type: "error", error: { type, message: `fake ${status}` } }));
  }
  ok();
}).listen(8199, "0.0.0.0", () => console.log(`fake claude :8199 mode=${mode}`));
