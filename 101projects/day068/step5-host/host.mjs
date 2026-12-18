// day68 ステップ5: 最小の MCP Apps のホスト（サーバー側）。画面（page.ts を esbuild で束ねたもの）を出し、/rpc を MCP サーバーへ中継する。
// トークンはここだけが持つ（環境変数 SNS_MCP_TOKEN。aud=MCP のもの）。ブラウザには返さない。
//   SNS_MCP_TOKEN=$(bash ../step3-token.sh read) node host.mjs   → http://127.0.0.1:8130/
import http from "node:http";
import { build } from "esbuild";

const MCP = process.env.SNS_MCP_URL ?? "http://127.0.0.1:8104/";
const TOKEN = process.env.SNS_MCP_TOKEN;
if (!TOKEN) throw new Error("SNS_MCP_TOKEN がありません");
const js = (await build({ entryPoints: [new URL("./page.ts", import.meta.url).pathname], bundle: true, format: "esm", write: false, minify: true })).outputFiles[0].text;
const page = `<!DOCTYPE html><html lang="ja"><meta charset="utf-8"><title>day68 MCP Apps</title>
<body style="font:14px system-ui;margin:16px"><h3>day68 の手元のホスト</h3><div id="app"></div><ol id="log" style="font-size:12px"></ol>
<script type="module">${js}</script></body></html>`;

// 2026-07-28: 握手なし。版・クライアントの情報は _meta に、method と名前はヘッダーにも載せる
const meta = { "io.modelcontextprotocol/protocolVersion": "2026-07-28", "io.modelcontextprotocol/clientInfo": { name: "day68-host", version: "0" },
  "io.modelcontextprotocol/clientCapabilities": { extensions: { "io.modelcontextprotocol/ui": { mimeTypes: ["text/html;profile=mcp-app"] } } } };
let id = 0;
async function forward(method, params) {
  const name = method === "tools/call" || method === "prompts/get" ? params.name : method === "resources/read" ? params.uri : undefined;
  const r = await fetch(MCP, { method: "POST", headers: { authorization: `Bearer ${TOKEN}`, "content-type": "application/json", accept: "application/json, text/event-stream",
    "mcp-protocol-version": "2026-07-28", "mcp-method": method, ...(name ? { "mcp-name": name } : {}) },
    body: JSON.stringify({ jsonrpc: "2.0", id: ++id, method, params: { ...params, _meta: meta } }) });
  const text = await r.text();
  const line = text.split("\n").find((l) => l.startsWith("data: ")) ?? text; // SSE でも JSON でも
  return JSON.parse(line.replace(/^data: /, ""));
}

http.createServer(async (req, res) => {
  if (req.method === "POST" && req.url === "/rpc") {
    let body = ""; for await (const c of req) body += c;
    const { method, params } = JSON.parse(body);
    if (!["tools/list", "tools/call", "resources/read"].includes(method)) { res.writeHead(400); return res.end(); }
    const out = await forward(method, params);
    res.writeHead(200, { "content-type": "application/json" }); return res.end(JSON.stringify(out));
  }
  // ホストの Cookie（iframe から読めないことを確かめる目印）
  res.writeHead(200, { "content-type": "text/html; charset=utf-8", "set-cookie": "host_session=secret-of-host; Path=/" });
  res.end(page);
}).listen(8130, "127.0.0.1", () => console.error("http://127.0.0.1:8130/"));
