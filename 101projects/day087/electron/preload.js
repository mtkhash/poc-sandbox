// 画面に見せる裏側の関数（day87 ステップ4）。contextBridge で出したものだけが、ページの window.sns に見える。
// ページで動く JS なら、どれでも（後から紛れ込んだものも）呼べる。誰からの呼び出しかは main が確かめる
const { contextBridge, ipcRenderer } = require("electron");

contextBridge.exposeInMainWorld("sns", {
  saveNote: (text) => ipcRenderer.invoke("save-note", String(text)),
});
