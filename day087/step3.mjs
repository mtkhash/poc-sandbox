// day87 ステップ3: 起動の速さとメモリ（Electron・Tauri・PWA の Chrome）。/login の画面で比べる
// 起動の速さ: 実行ファイルを起動した時刻から、ページの読み込みが終わるまで（ shell は DAY87_LOADED_FILE に epoch ms を書く。Chrome は loadEventEnd）
// メモリ: 読み込みの 5 秒後に、各プロセスの RSS（ps）と footprint（/usr/bin/footprint）
// 使い方: node step3.mjs <scratchpad の場所> > step3.txt
import { execFileSync, spawn } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import { chromium } from "playwright";

const HERE = path.dirname(new URL(import.meta.url).pathname);
const TMP = process.argv[2] ?? "/tmp/day87";
fs.mkdirSync(TMP, { recursive: true });
const RUNS = 5;
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const log = (...a) => console.log(...a);

const APPS = {
  electron: path.join(HERE, "electron/dist/mac-arm64/SNS Electron.app/Contents/MacOS/SNS Electron"),
  tauri: path.join(HERE, "tauri/src-tauri/target/release/bundle/macos/SNS Tauri.app/Contents/MacOS/day87-tauri"),
};
const CHROME = "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome";

// pid・ppid・rss（KB）・コマンド（引数込み）
function ps() {
  const out = execFileSync("ps", ["-axww", "-o", "pid=,ppid=,rss=,command="], { encoding: "utf8", maxBuffer: 64 << 20 });
  return out.split("\n").filter(Boolean).map((l) => {
    const m = l.trim().match(/^(\d+)\s+(\d+)\s+(\d+)\s+(.*)$/);
    return { pid: +m[1], ppid: +m[2], rss: +m[3], cmd: m[4] };
  });
}
const descendants = (root, list) => {
  const out = new Set([root]);
  let grew = true;
  while (grew) {
    grew = false;
    for (const p of list) if (!out.has(p.pid) && out.has(p.ppid)) { out.add(p.pid); grew = true; }
  }
  return out;
};
function footprint(pid) {
  try {
    const out = execFileSync("/usr/bin/footprint", ["-p", String(pid), "-f", "bytes"], { encoding: "utf8", stdio: ["ignore", "pipe", "pipe"] });
    const m = out.match(/Footprint: (\d+) B/);
    return m ? Math.round(+m[1] / 1024) : `解析できない`;
  } catch (e) {
    return `失敗: ${String(e.stderr ?? e).trim().split("\n")[0]}`;
  }
}
// 名前は実行ファイルの名前（.app の中の Helper の名前・XPC の名前）と、Chrome は --type=
function label(cmd) {
  const exe = cmd.split(" --")[0];
  const base = exe.split("/").pop();
  const type = cmd.match(/--type=(\S+)/)?.[1];
  return type ? `${base} [${type}]` : base;
}
function measure(pids, list) {
  const rows = list.filter((p) => pids.has(p.pid)).map((p) => ({ pid: p.pid, name: label(p.cmd), rss: p.rss, fp: footprint(p.pid) }));
  const sum = (k) => rows.reduce((a, r) => a + (typeof r[k] === "number" ? r[k] : 0), 0);
  return { rows, rss: sum("rss"), fp: sum("fp") };
}
const fmtRows = (rows) => rows.map((r) => `| ${r.pid} | ${r.name} | ${r.rss} | ${r.fp} |`).join("\n");

async function waitGone(pids, ms = 10000) {
  const t = Date.now();
  while (Date.now() - t < ms) {
    const alive = ps().filter((p) => pids.has(p.pid));
    if (!alive.length) return [];
    await sleep(200);
  }
  return ps().filter((p) => pids.has(p.pid)).map((p) => `${p.pid} ${label(p.cmd)}`);
}

// shell を1回起動して測る
async function runShell(kind) {
  const loaded = path.join(TMP, `${kind}-loaded`);
  fs.rmSync(loaded, { force: true });
  const before = new Set(ps().map((p) => p.pid));
  const t0 = Date.now();
  const child = spawn(APPS[kind], [], { env: { ...process.env, DAY87_LOADED_FILE: loaded }, stdio: "ignore" });
  let t1 = null;
  while (Date.now() - t0 < 30000) {
    if (fs.existsSync(loaded) && fs.readFileSync(loaded, "utf8")) { t1 = +fs.readFileSync(loaded, "utf8"); break; }
    await sleep(20);
  }
  await sleep(5000);
  const list = ps();
  const mine = descendants(child.pid, list);
  const fresh = list.filter((p) => !before.has(p.pid) && p.pid !== process.pid);
  // WebKit の XPC（親は launchd）。起動の前になかったものを、Tauri の分として数える
  const webkit = fresh.filter((p) => /com\.apple\.WebKit/.test(p.cmd));
  if (kind === "tauri") for (const p of webkit) mine.add(p.pid);
  const others = fresh.filter((p) => !mine.has(p.pid) && !/^(ps|footprint)\b/.test(label(p.cmd))).map((p) => `${p.pid} ${label(p.cmd)}`);
  const m = measure(mine, list);
  child.kill("SIGTERM");
  const left = await waitGone(mine);
  return { load: t1 ? t1 - t0 : null, ...m, others, left };
}

// Chrome を別の空のプロファイルで起動し、--app のウィンドウで /login を開いて測る
const UDD = path.join(TMP, "chrome-profile");
async function connectPage(port, match, t0) {
  let browser;
  while (Date.now() - t0 < 30000) {
    try { browser = await chromium.connectOverCDP(`http://127.0.0.1:${port}`); break; } catch { await sleep(50); }
  }
  if (!browser) throw new Error("CDP に繋がらない");
  let page;
  while (Date.now() - t0 < 30000 && !page) {
    page = browser.contexts().flatMap((c) => c.pages()).find((p) => p.url().includes(match));
    if (!page) await sleep(50);
  }
  if (!page) throw new Error(`ウィンドウが見つからない ${match}`);
  await page.waitForLoadState("load");
  const end = await page.evaluate(() => performance.timing.loadEventEnd);
  return { browser, end };
}
async function runChrome(i) {
  const port = 9333;
  const before = new Set(ps().map((p) => p.pid));
  const t0 = Date.now();
  const child = spawn(CHROME, [`--user-data-dir=${UDD}`, "--no-first-run", "--no-default-browser-check", `--remote-debugging-port=${port}`, "--app=http://localhost:8100/login"], { stdio: "ignore" });
  const a = await connectPage(port, "/login", t0);
  await sleep(5000);
  let list = ps();
  const mineA = descendants(child.pid, list);
  for (const p of list) if (!before.has(p.pid) && p.cmd.includes(UDD)) mineA.add(p.pid);
  const mA = measure(mineA, list);
  const othersA = list.filter((p) => !before.has(p.pid) && !mineA.has(p.pid) && !/^(ps|footprint)\b/.test(label(p.cmd))).map((p) => `${p.pid} ${label(p.cmd)}`);

  // (b) 同じプロファイルで、もう1つ --app のウィンドウを開く（動いている Chrome に渡して、起動した方はすぐ終わる）
  const t0b = Date.now();
  spawn(CHROME, [`--user-data-dir=${UDD}`, "--app=http://localhost:8100/login?w=2"], { stdio: "ignore" });
  let page2;
  while (Date.now() - t0b < 30000 && !page2) {
    page2 = a.browser.contexts().flatMap((c) => c.pages()).find((p) => p.url().includes("w=2"));
    if (!page2) await sleep(50);
  }
  let endB = null;
  if (page2) { await page2.waitForLoadState("load"); endB = await page2.evaluate(() => performance.timing.loadEventEnd); }
  await sleep(5000);
  list = ps();
  const mineB = descendants(child.pid, list);
  for (const p of list) if (!before.has(p.pid) && p.cmd.includes(UDD)) mineB.add(p.pid);
  const mB = measure(mineB, list);
  const added = new Set([...mineB].filter((p) => !mineA.has(p)));
  const mAdded = measure(added, list);
  await a.browser.close().catch(() => {}); // CDP の接続を切るだけ（connectOverCDP なので Chrome は止まらない）
  child.kill("SIGTERM");
  const left = await waitGone(mineB);
  return { loadA: a.end - t0, loadB: endB ? endB - t0b : null, mA, mB, mAdded, othersA, left };
}

const median = (xs) => { const s = xs.filter((x) => x != null).sort((a, b) => a - b); return s.length ? s[Math.floor(s.length / 2)] : null; };

log(`# day87 ステップ3（${new Date().toISOString()}）`);
log(`macOS: ${execFileSync("sw_vers", ["-productVersion"], { encoding: "utf8" }).trim()}`);
log(`Safari・ほかの WebKit のアプリ（測る前）: ${ps().filter((p) => /Safari|com\.apple\.WebKit/.test(p.cmd)).map((p) => `${p.pid} ${label(p.cmd)}`).join(", ") || "なし"}`);

for (const kind of ["electron", "tauri"]) {
  log(`\n## ${kind}`);
  const res = [];
  for (let i = 0; i <= RUNS; i++) {
    const r = await runShell(kind);
    log(`${i === 0 ? "慣らし" : `${i} 回目`}: 読み込みまで ${r.load} ms・RSS 合計 ${r.rss} KB・footprint 合計 ${r.fp} KB・プロセス ${r.rows.length} 個`);
    if (r.others.length) log(`  ほかに新しく立ったプロセス: ${r.others.join(", ")}`);
    if (r.left.length) log(`  止めて 10 秒後も残ったプロセス: ${r.left.join(", ")}`);
    if (i > 0) res.push(r);
    if (i === 1) log(`  内訳（1 回目）\n| pid | プロセス | RSS（KB） | footprint（KB） |\n|---|---|---|---|\n${fmtRows(r.rows)}`);
    await sleep(2000);
  }
  log(`真ん中: 読み込みまで ${median(res.map((r) => r.load))} ms・RSS 合計 ${median(res.map((r) => r.rss))} KB・footprint 合計 ${median(res.map((r) => r.fp))} KB`);
}

log(`\n## PWA（Chrome ${execFileSync(CHROME, ["--version"], { encoding: "utf8" }).trim()}、空のプロファイル）`);
const cres = [];
for (let i = 0; i <= RUNS; i++) {
  const r = await runChrome(i);
  log(`${i === 0 ? "慣らし" : `${i} 回目`}: (a) 起動から読み込みまで ${r.loadA} ms・RSS ${r.mA.rss} KB・footprint ${r.mA.fp} KB・プロセス ${r.mA.rows.length} 個 / (b) 2 つ目のウィンドウの読み込みまで ${r.loadB} ms・増えたプロセス ${r.mAdded.rows.length} 個 RSS ${r.mAdded.rss} KB footprint ${r.mAdded.fp} KB・全体の footprint の増え ${r.mB.fp - r.mA.fp} KB`);
  if (r.othersA.length) log(`  ほかに新しく立ったプロセス: ${r.othersA.join(", ")}`);
  if (r.left.length) log(`  止めて 10 秒後も残ったプロセス: ${r.left.join(", ")}`);
  if (i === 1) {
    log(`  (a) の内訳（1 回目）\n| pid | プロセス | RSS（KB） | footprint（KB） |\n|---|---|---|---|\n${fmtRows(r.mA.rows)}`);
    log(`  (b) で増えたプロセス（1 回目）\n| pid | プロセス | RSS（KB） | footprint（KB） |\n|---|---|---|---|\n${fmtRows(r.mAdded.rows)}`);
  }
  if (i > 0) cres.push(r);
  await sleep(2000);
}
log(`真ん中: (a) 読み込みまで ${median(cres.map((r) => r.loadA))} ms・RSS ${median(cres.map((r) => r.mA.rss))} KB・footprint ${median(cres.map((r) => r.mA.fp))} KB / (b) 読み込みまで ${median(cres.map((r) => r.loadB))} ms・増えたプロセスの footprint ${median(cres.map((r) => r.mAdded.fp))} KB・全体の footprint の増え ${median(cres.map((r) => r.mB.fp - r.mA.fp))} KB`);
