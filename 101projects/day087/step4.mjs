// day87 ステップ4: shell のウィンドウの中でログインできるか・画面から裏側を呼べるか（Electron・Tauri）と、PWA（Chromium）でできること。
// 使い方: node step4.mjs <remote なしの Tauri の .app> <remote ありの Tauri の .app>   （step4.sh が作って渡す）
import { spawn } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { chromium, _electron } from "playwright";

const BASE = "http://localhost:8100";
const [TAURI_NOREMOTE, TAURI_REMOTE] = process.argv.slice(2);
const ELECTRON_EXE = fileURLToPath(new URL("./electron/dist/mac-arm64/SNS Electron.app/Contents/MacOS/SNS Electron", import.meta.url));
const tauriExe = (app) => path.join(app, "Contents/MacOS/day87-tauri");
const NAME = `d87s4_${Date.now().toString(36)}`;
const PASSWORD = "day87 の境界を試すためのパスワード";
const TMP = fs.mkdtempSync(path.join(os.tmpdir(), "day87-step4-"));
const log = (...a) => console.log(...a);
const wrote = new Set(); // 書かれた notes のファイル（最後に消す）

// 0. 利用者を作る（Chromium で /register）
{
  const b = await chromium.launch();
  const p = await b.newPage();
  await p.goto(`${BASE}/register`);
  await p.fill('input[name="name"]', NAME);
  await p.fill('input[name="displayName"]', NAME);
  await p.fill('input[name="password"]', PASSWORD);
  await p.click('button:has-text("登録する")');
  await p.waitForURL(`${BASE}/`);
  await b.close();
  log(`## 利用者 ${NAME} を作った`);
}

// ---- Electron ----
async function electron(env, fn) {
  const app = await _electron.launch({ executablePath: ELECTRON_EXE, env: { ...process.env, ...env } });
  try {
    const page = await app.firstWindow();
    await page.waitForURL(/\/login/);
    await page.waitForLoadState("networkidle");
    return await fn(app, page);
  } finally {
    await app.close();
  }
}

// ページに後から JS を入れて saveNote を呼ぶ（XSS の代わり）。page.evaluate は開発者ツールの入力欄と同じ、ページの世界で動く
const callSave = (page, text) =>
  page.evaluate(async (t) => {
    try { return { ok: await window.sns.saveNote(t) }; } catch (e) { return { error: String(e) }; }
  }, text);

// DOM に差し込んだインラインの <script>（本物の XSS の形）。SNS の CSP（nonce・ハッシュ）が止めるか
const injectScript = (page) =>
  page.evaluate(async () => {
    window.__d87 = "not-run";
    const s = document.createElement("script");
    s.textContent = "window.__d87 = 'ran'; window.sns.saveNote('day87 from injected script').then((p) => { window.__d87 = 'ran-saved:' + p; }).catch((e) => { window.__d87 = 'ran-error:' + e; });";
    document.body.appendChild(s);
    await new Promise((ok) => setTimeout(ok, 1000));
    return window.__d87;
  });

const note = (r) => {
  if (r?.ok) { wrote.add(r.ok); return { ...r, exists: fs.existsSync(r.ok) }; }
  return r;
};

log("\n## Electron (a)(b): 送り手の確認なし（DAY87_SENDER_CHECK=0）");
await electron({ DAY87_SENDER_CHECK: "0" }, async (_app, page) => {
  const consoleMsgs = [];
  page.on("console", (m) => consoleMsgs.push(`${m.type()}: ${m.text().slice(0, 300)}`));
  log(JSON.stringify(await page.evaluate(() => ({ url: location.href, require: typeof require, process: typeof process, sns: typeof window.sns, snsKeys: window.sns ? Object.keys(window.sns) : null }))));
  log("evaluate から saveNote:", JSON.stringify(note(await callSave(page, "day87 from evaluate"))));
  const inj = await injectScript(page);
  log("DOM に差し込んだ <script>:", inj);
  log("その間のコンソール:", JSON.stringify(consoleMsgs.filter((m) => /Content Security Policy|CSP|script/i.test(m))));
  if (inj.startsWith("ran-saved:")) wrote.add(inj.slice("ran-saved:".length));
});

log("\n## Electron (c): 送り手の確認あり（既定。http://localhost:8100 だけ受ける）");
await electron({}, async (_app, page) => {
  log("localhost:8100 の evaluate から saveNote:", JSON.stringify(note(await callSave(page, "day87 from evaluate (checked)"))));
  // 別のオリジン（127.0.0.1 は localhost と別のオリジン）に移ってから呼ぶ。preload は同じように window.sns を出す
  await page.goto("http://127.0.0.1:8100/login");
  log("127.0.0.1:8100 の evaluate から saveNote:", JSON.stringify(note(await callSave(page, "day87 from other origin"))), "url:", page.url());
});

log("\n## Electron: ログイン");
await electron({}, async (app, page) => {
  await page.fill('input[name="name"]', NAME);
  await page.fill('input[name="password"]', PASSWORD);
  await page.click('form button:has-text("ログイン")');
  await page.waitForTimeout(5000);
  const r = await page.evaluate(() => ({ url: location.pathname, h1: document.querySelector("h1")?.textContent ?? null, alerts: [...document.querySelectorAll('[role="alert"]')].map((a) => a.textContent).filter(Boolean) }));
  const cookies = await app.evaluate(({ session }) => session.defaultSession.cookies.get({ url: "http://localhost:8100" }));
  log(JSON.stringify(r));
  log("cookies:", JSON.stringify(cookies.map((c) => `${c.name}(secure=${c.secure},httpOnly=${c.httpOnly})`)));
  const userData = await app.evaluate(({ app }) => app.getPath("userData"));
  log("userData:", userData);
});

// ---- Tauri ----
// 実行ファイルを直接起動し、Rust の実験用の口（DAY87_LAB）が DAY87_RESULT に "done" を書くまで待つ
async function tauri(appPath, lab, label) {
  const out = path.join(TMP, `${label}.txt`);
  const child = spawn(tauriExe(appPath), [], {
    env: { ...process.env, DAY87_LAB: lab, DAY87_RESULT: out, DAY87_NAME: NAME, DAY87_PASS: PASSWORD },
    stdio: ["ignore", "pipe", "pipe"],
  });
  let stderr = "";
  child.stderr.on("data", (d) => (stderr += d));
  const t0 = Date.now();
  while (Date.now() - t0 < 30000) {
    if (fs.existsSync(out) && fs.readFileSync(out, "utf8").includes("done")) break;
    await new Promise((ok) => setTimeout(ok, 200));
  }
  child.kill("SIGTERM");
  await new Promise((ok) => setTimeout(ok, 500));
  log(`\n## Tauri ${label}（DAY87_LAB=${lab}）`);
  log(fs.existsSync(out) ? fs.readFileSync(out, "utf8").trim() : "(結果なし。30 秒で打ち切り)");
  if (stderr.trim()) log("stderr:", stderr.trim().slice(0, 800));
  if (fs.existsSync(out)) {
    for (const m of fs.readFileSync(out, "utf8").matchAll(/(\/Users\/[^"\\]+?\/notes\/\d+\.txt)/g)) wrote.add(m[1]);
  }
}

await tauri(TAURI_NOREMOTE, "ipc", "(d) remote なし");
await tauri(TAURI_NOREMOTE, "other", "(d') remote なし・127.0.0.1 に移ってから");
await tauri(TAURI_REMOTE, "ipc", "(e)(f) remote あり");
await tauri(TAURI_REMOTE, "other", "(e') remote あり（localhost だけ）・127.0.0.1 に移ってから");
await tauri(TAURI_REMOTE, "login", "ログイン");

// ---- PWA（Chromium） ----
log("\n## PWA（Playwright の Chromium、/login）");
{
  const b = await chromium.launch();
  const p = await b.newPage();
  await p.goto(`${BASE}/login`);
  const r = await p.evaluate(async () => {
    const out = { showSaveFilePicker: typeof window.showSaveFilePicker, showDirectoryPicker: typeof window.showDirectoryPicker, notification: typeof Notification === "undefined" ? "undefined" : Notification.permission };
    // Playwright の evaluate は利用者の操作の扱い（userGesture）で動くので、それで呼んだ時と、6 秒待って操作の扱いが切れてから呼んだ時
    out.activationAtEvaluate = navigator.userActivation?.isActive;
    try { await window.showSaveFilePicker({ suggestedName: "note.txt" }); out.pickerInEvaluate = "開いた"; } catch (e) { out.pickerInEvaluate = `${e.name}: ${e.message}`; }
    await new Promise((ok) => setTimeout(ok, 6000));
    out.activationAfter6s = navigator.userActivation?.isActive;
    try { await window.showSaveFilePicker({ suggestedName: "note.txt" }); out.pickerNoGesture = "開いた"; } catch (e) { out.pickerNoGesture = `${e.name}: ${e.message}`; }
    // OPFS（オリジンごとの非公開の置き場所）。利用者のフォルダではなく、ブラウザの中の場所
    try {
      const root = await navigator.storage.getDirectory();
      const fh = await root.getFileHandle("note.txt", { create: true });
      const w = await fh.createWritable(); await w.write("day87 from OPFS"); await w.close();
      out.opfs = `書けた（${(await fh.getFile()).size} バイト、名前 ${fh.name}）`;
    } catch (e) { out.opfs = `${e.name}: ${e.message}`; }
    // ダウンロード（a[download]）は、ブラウザのダウンロードの場所にしか置けず、場所は選べない
    out.anchorDownload = "download" in document.createElement("a");
    return out;
  });
  log(JSON.stringify(r));
  await b.close();
}

// 書かれた notes を記録して消す
log("\n## 書かれた notes のファイル（最後に消した）");
for (const f of wrote) {
  log(`${f} 有無=${fs.existsSync(f)}`);
  fs.rmSync(f, { force: true });
}
fs.rmSync(TMP, { recursive: true, force: true });
