// SNS（http://localhost:8100）を窓に開くだけ（day87 ステップ2）。
// 画面は Node に触れない（contextIsolation・sandbox・nodeIntegration なし）。preload はまだない
const { app, BrowserWindow } = require("electron");

app.whenReady().then(() => {
  const win = new BrowserWindow({
    width: 900,
    height: 700,
    title: "SNS (Electron)",
    webPreferences: { contextIsolation: true, sandbox: true, nodeIntegration: false },
  });
  win.loadURL("http://localhost:8100");
});

app.on("window-all-closed", () => app.quit());
