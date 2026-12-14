// SNS（http://localhost:8100）をウィンドウに開く shell（day87 ステップ2）。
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
  checkUpdate();
});

// 自動更新を試す口（day87 ステップ5）。DAY87_UPDATE_FEED（更新を確かめる URL）がある時だけ開く。
// mac の autoUpdater は Squirrel.Mac。出来事とエラーの文言を DAY87_UPDATE_LOG のファイルに1行ずつ書く
function checkUpdate() {
  const feed = process.env.DAY87_UPDATE_FEED;
  if (!feed) return;
  const { autoUpdater } = require("electron");
  const out = process.env.DAY87_UPDATE_LOG;
  const rec = (name, detail = "") => out && fs.appendFileSync(out, `${Date.now()} ${app.getVersion()} ${name} ${detail}\n`);
  for (const ev of ["checking-for-update", "update-available", "update-not-available", "update-downloaded"]) {
    autoUpdater.on(ev, (...a) => rec(ev, ev === "update-downloaded" ? JSON.stringify(a.slice(1, 3)) : ""));
  }
  autoUpdater.on("error", (e) => rec("error", String(e?.message ?? e)));
  try {
    autoUpdater.setFeedURL({ url: feed });
    autoUpdater.checkForUpdates();
  } catch (e) {
    rec("throw", String(e?.message ?? e));
  }
}

app.on("window-all-closed", () => app.quit());
