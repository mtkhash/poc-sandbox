// オフラインからの合流を、段落ごとの後勝ち（ステップ2）と Yjs（ステップ3）で比べる（day39 ステップ4）。
// ブラウザは使わず、Node の WebSocket で各サーバーと同じ言葉を話す。サーバーは子プロセスで立てる。
// 使い方: node step4/merge.mjs
import { spawn } from "node:child_process";
import * as Y from "yjs";

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const LWW_PORT = 8040;
const Y_PORT = 8041;

function start(script, port) {
  const p = spawn("node", ["--no-warnings", script], { env: { ...process.env, PORT: port, LAG_MS: 0 } });
  return new Promise((r) => p.stdout.once("data", () => r(p)));
}
const servers = [
  await start(new URL("../step2/server.mjs", import.meta.url).pathname, LWW_PORT),
  await start(new URL("../step3/server.mjs", import.meta.url).pathname, Y_PORT),
];

// --- 段落ごとの後勝ち: オフラインの間の操作を送信待ちの列（outbox）に溜め、戻ったら順に送る
class LwwClient {
  blocks = [];
  outbox = [];
  outboxBytes = 0;
  connect() {
    return new Promise((resolve) => {
      this.ws = new WebSocket(`ws://localhost:${LWW_PORT}`);
      this.ws.onmessage = (e) => {
        const msg = JSON.parse(e.data);
        if (msg.type === "init") {
          this.blocks = msg.blocks; // サーバーの今の状態で置き換えてから、溜めた分を送る
          for (const op of this.outbox) {
            this.apply(op);
            this.ws.send(JSON.stringify(op));
          }
          this.outbox = [];
          resolve();
        } else if (msg.type === "op") this.apply(msg.op);
      };
    });
  }
  offline() {
    this.ws.close();
    this.ws = null;
  }
  apply(op) {
    const i = this.blocks.findIndex((b) => b.id === op.id);
    if (op.type === "set" && i >= 0) this.blocks[i].text = op.text;
    if (op.type === "delete" && i >= 0) this.blocks.splice(i, 1);
  }
  send(op) {
    this.apply(op);
    const raw = JSON.stringify(op);
    if (this.ws) this.ws.send(raw);
    else {
      this.outbox.push(op);
      this.outboxBytes += raw.length;
    }
  }
  append(line, s) {
    const b = this.blocks[line - 1];
    this.send({ type: "set", id: b.id, text: b.text + s });
  }
  backspace(line) {
    const b = this.blocks[line - 1];
    this.send({ type: "set", id: b.id, text: b.text.slice(0, -1) });
  }
  deleteLine(line) {
    this.send({ type: "delete", id: this.blocks[line - 1].id });
  }
  text() {
    return this.blocks.map((b) => b.text).join("\n");
  }
}

// --- Yjs: オフラインの間の変更は Y.Doc に残る。つなぐ時に state vector を見せ合い、足りない分だけ送り合う
class YClient {
  doc = new Y.Doc();
  ytext = this.doc.getText("memo");
  sync = {};
  constructor() {
    this.doc.on("update", (u, origin) => {
      if (origin !== "remote" && this.ws?.readyState === 1) this.ws.send(this.frame(0, u));
    });
  }
  frame(type, payload) {
    const out = new Uint8Array(payload.length + 1);
    out[0] = type;
    out.set(payload, 1);
    return out;
  }
  connect() {
    return new Promise((resolve) => {
      this.ws = new WebSocket(`ws://localhost:${Y_PORT}`);
      this.ws.binaryType = "arraybuffer";
      this.ws.onopen = () => {
        const sv = Y.encodeStateVector(this.doc);
        this.sync = { mySv: sv.length };
        this.ws.send(this.frame(2, sv));
      };
      this.ws.onmessage = (e) => {
        const buf = new Uint8Array(e.data);
        if (buf[0] === 2) {
          const diff = Y.encodeStateAsUpdate(this.doc, buf.subarray(1));
          Object.assign(this.sync, { serverSv: buf.length - 1, sent: diff.length });
          this.ws.send(this.frame(0, diff));
        } else if (buf[0] === 0) {
          Y.applyUpdate(this.doc, buf.subarray(1), "remote");
          if (this.sync.received == null) {
            this.sync.received = buf.length - 1;
            resolve();
          }
        }
      };
    });
  }
  offline() {
    this.ws.close();
    this.ws = null;
  }
  lineEnd(line) {
    const lines = this.ytext.toString().split("\n");
    return lines.slice(0, line).reduce((n, l) => n + l.length + 1, 0) - 1;
  }
  append(line, s) {
    this.ytext.insert(this.lineEnd(line), s);
  }
  backspace(line) {
    this.ytext.delete(this.lineEnd(line) - 1, 1);
  }
  deleteLine(line) {
    const end = this.lineEnd(line);
    const start = end - this.ytext.toString().split("\n")[line - 1].length;
    this.ytext.delete(start, end - start + 1); // 改行ごと
  }
  text() {
    return this.ytext.toString();
  }
}

async function reset(port, seed) {
  await fetch(`http://localhost:${port}/reset`, { method: "POST", body: port === LWW_PORT ? JSON.stringify(seed) : seed.join("\n") });
}
async function serverText(port) {
  const s = await (await fetch(`http://localhost:${port}/state`)).json();
  return port === LWW_PORT ? s.blocks.map((b) => b.text).join("\n") : s.text;
}

async function scenario(label, Client, port, seed, offlineWork, onlineWork) {
  await reset(port, seed);
  const a = new Client();
  const b = new Client();
  await a.connect();
  await b.connect();
  a.offline();
  offlineWork(a);
  onlineWork(b);
  await sleep(300);
  const t0 = performance.now();
  await a.connect();
  const ms = (performance.now() - t0).toFixed(1);
  await sleep(300);
  const [ta, tb, ts] = [a.text(), b.text(), await serverText(port)];
  const same = ta === tb && tb === ts;
  const back =
    Client === LwwClient
      ? `戻る時に送った列 ${a.outboxBytes}B`
      : `戻る時: A の state vector ${a.sync.mySv}B・サーバーの ${a.sync.serverSv}B、A→サーバー ${a.sync.sent}B、サーバー→A ${a.sync.received}B（全体は ${Y.encodeStateAsUpdate(a.doc).length}B）`;
  console.log(`${label}: ${JSON.stringify(ts)} 3か所の一致=${same}${same ? "" : ` A=${JSON.stringify(ta)} B=${JSON.stringify(tb)}`}\n  ${back} 合流 ${ms}ms`);
  a.offline();
  b.offline();
}

for (const [name, Client, port] of [
  ["後勝ち", LwwClient, LWW_PORT],
  ["Yjs", YClient, Y_PORT],
]) {
  await scenario(
    `${name} 同じ所を触る`,
    Client,
    port,
    ["top", "middle", "end"],
    (a) => {
      for (let i = 0; i < 20; i++) a.append(1, "a");
      a.deleteLine(2);
    },
    (b) => {
      for (let i = 0; i < 5; i++) b.append(1, "c");
      for (let i = 0; i < 20; i++) b.append(2, "b");
    },
  );
  await scenario(
    `${name} 長いオフライン`,
    Client,
    port,
    ["top", "end"],
    (a) => {
      for (let i = 0; i < 1000; i++) a.append(1, "a");
      for (let i = 0; i < 500; i++) a.backspace(1);
    },
    (b) => b.append(2, "b"),
  );
}

for (const s of servers) s.kill();
