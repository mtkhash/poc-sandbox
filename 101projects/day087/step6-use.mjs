// day87 ステップ6: shell を一度使う（SNS に登録した利用者でログインして閉じる）。この後、.app を消してホームに残るものを数える
// 使い方: node step6-use.mjs <Electron の .app> <Tauri の .app>
//   Electron は Playwright の _electron で操作し、Tauri はステップ4の実験用の口（DAY87_LAB=login）でフォームを埋めて送る
import { spawn } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { chromium, _electron } from "playwright";

const BASE = "http://localhost:8100";
const [ELECTRON_APP, TAURI_APP] = process.argv.slice(2);
const NAME = `d87s6_${Date.now().toString(36)}`;
const PASSWORD = "day87 の入れ方を試すためのパスワード";
const TMP = fs.mkdtempSync(path.join(os.tmpdir(), "day87-step6-"));
const log = (...a) => console.log(...a);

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
  log(`## 利用者を作った`);
}

// 1. Electron: ログインして、タイムラインが出たら閉じる（app.close はウィンドウを閉じてアプリを終える）
{
  const app = await _electron.launch({ executablePath: path.join(ELECTRON_APP, "Contents/MacOS/SNS Electron") });
  const page = await app.firstWindow();
  await page.waitForURL(/\/login/);
  await page.fill('input[name="name"]', NAME);
  await page.fill('input[name="password"]', PASSWORD);
  await page.click('button:has-text("ログイン")');
  await page.waitForURL(`${BASE}/`);
  log(`## Electron: ログインの後 ${new URL(page.url()).pathname}・h1=${await page.locator("h1").first().textContent()}`);
  await page.waitForTimeout(2000);
  await app.close();
}

// 2. Tauri: 実験用の口でログインし、結果が書かれたら SIGTERM で止める
{
  const out = path.join(TMP, "tauri-login.txt");
  const child = spawn(path.join(TAURI_APP, "Contents/MacOS/day87-tauri"), [], {
    env: { ...process.env, DAY87_LAB: "login", DAY87_RESULT: out, DAY87_NAME: NAME, DAY87_PASS: PASSWORD },
    stdio: "ignore",
  });
  const t0 = Date.now();
  while (Date.now() - t0 < 30000) {
    if (fs.existsSync(out) && fs.readFileSync(out, "utf8").includes("done")) break;
    await new Promise((ok) => setTimeout(ok, 200));
  }
  await new Promise((ok) => setTimeout(ok, 2000));
  child.kill("SIGTERM");
  await new Promise((ok) => setTimeout(ok, 1000));
  const r = fs.existsSync(out) ? fs.readFileSync(out, "utf8") : "(結果なし)";
  log(`## Tauri: ${r.split("\n").filter((l) => /url|login|sid|done/i.test(l)).join(" / ").slice(0, 400)}`);
}
fs.rmSync(TMP, { recursive: true, force: true });
