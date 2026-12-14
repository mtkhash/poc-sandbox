// SNS（http://localhost:8100）をウィンドウに開く shell （day87 ステップ2）。
// 画面は Node に触れない（contextIsolation・sandbox・nodeIntegration なし）。裏側は preload.js が出す window.sns だけ（day87 ステップ4）
const { app, BrowserWindow, ipcMain } = require("electron");
const fs = require("node:fs");
const path = require("node:path");

const ALLOWED_ORIGIN = "http://localhost:8100";

// メモを userData/notes/ に1ファイル書き、パスを返す（day87 ステップ4）。
// 呼んだフレームのオリジンが SNS の時だけ受ける。DAY87_SENDER_CHECK=0 で確認を外す（比べるための版）
ipcMain.handle("save-note", (event, text) => {
  const origin = new URL(event.senderFrame.url).origin;
  if (process.env.DAY87_SENDER_CHECK !== "0" && origin !== ALLOWED_ORIGIN) throw new Error(`拒否: ${origin} からの save-note`);
  const dir = path.join(app.getPath("userData"), "notes");
  fs.mkdirSync(dir, { recursive: true });
  const p = path.join(dir, `${Date.now()}.txt`);
  fs.writeFileSync(p, String(text));
  return p;
});

app.whenReady().then(() => {
  const win = new BrowserWindow({
    width: 900,
    height: 700,
    title: "SNS (Electron)",
    webPreferences: { contextIsolation: true, sandbox: true, nodeIntegration: false, preload: path.join(__dirname, "preload.js") },
  });
  // 読み込みが終わった時刻（epoch ms）を、DAY87_LOADED_FILE のファイルに書く（day87 ステップ3）。環境変数がなければ何もしない
  const out = process.env.DAY87_LOADED_FILE;
  if (out) win.webContents.once("did-finish-load", () => fs.writeFileSync(out, String(Date.now())));
  win.loadURL("http://localhost:8100"); // / はログインしていないので /login へ 307（Tauri と同じ）
});

app.on("window-all-closed", () => app.quit());
