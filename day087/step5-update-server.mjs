// day87 ステップ5 (g)(h): 手元の更新のサーバー。127.0.0.1:8787 で、要求を1行ずつ標準出力に書く。
//   GET /electron/update  → Squirrel.Mac の形 {"url": zip の URL}（DAY87_E_ZIP）
//   GET /electron/app.zip → DAY87_E_ZIP のファイル
//   GET /tauri/latest.json → DAY87_T_JSON のファイル（tauri-plugin-updater の形）
//   GET /tauri/app.tar.gz → DAY87_T_TGZ のファイル
import fs from "node:fs";
import http from "node:http";

const PORT = 8787;
const files = { "/electron/app.zip": process.env.DAY87_E_ZIP, "/tauri/latest.json": process.env.DAY87_T_JSON, "/tauri/app.tar.gz": process.env.DAY87_T_TGZ };

http.createServer((req, res) => {
  console.log(`${Date.now()} ${req.method} ${req.url} ${req.headers["user-agent"] ?? ""}`);
  if (req.url === "/electron/update") {
    res.writeHead(200, { "content-type": "application/json" });
    return res.end(JSON.stringify({ url: `http://127.0.0.1:${PORT}/electron/app.zip`, name: "0.2.0" }));
  }
  const f = files[req.url];
  if (f && fs.existsSync(f)) {
    res.writeHead(200, { "content-length": fs.statSync(f).size });
    return fs.createReadStream(f).pipe(res);
  }
  res.writeHead(404).end();
}).listen(PORT, "127.0.0.1", () => console.log(`listening ${PORT}`));
