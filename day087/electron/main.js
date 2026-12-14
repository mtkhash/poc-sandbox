// SNS（http://localhost:8100）を窓に開くだけ（day87 ステップ2）。
// 画面は Node に触れない（contextIsolation・sandbox・nodeIntegration なし）。preload はまだない
const { app, BrowserWindow } = require("electron");
const fs = require("node:fs");

app.whenReady().then(() => {
  const win = new BrowserWindow({
    width: 900,
    height: 700,
    title: "SNS (Electron)",
    webPreferences: { contextIsolation: true, sandbox: true, nodeIntegration: false },
  });
  // 読み込みが終わった時刻（epoch ms）を、DAY87_LOADED_FILE のファイルに書く（day87 ステップ3）。環境変数がなければ何もしない
  const out = process.env.DAY87_LOADED_FILE;
  if (out) win.webContents.once("did-finish-load", () => fs.writeFileSync(out, String(Date.now())));
  win.loadURL("http://localhost:8100"); // / はログインしていないので /login へ 307（Tauri と同じ）
});

app.on("window-all-closed", () => app.quit());
