// textarea を Y.Text につなぐ（day39 ステップ3）。サーバーが esbuild でまとめて /client.js で配る。
import * as Y from "yjs";
import { Awareness, encodeAwarenessUpdate, applyAwarenessUpdate } from "y-protocols/awareness";

const DOC = 0;
const AWARENESS = 1;
const name = new URLSearchParams(location.search).get("name") ?? "?";

const ydoc = new Y.Doc();
const ytext = ydoc.getText("memo");
const awareness = new Awareness(ydoc);
const ta = document.getElementById("memo");
const peersEl = document.getElementById("peers");
const status = document.getElementById("status");
window.lab = { Y, ydoc, ytext, awareness }; // 実験のスクリプトから覗くため

const SV = 2;
const frame = (type, payload) => {
  const out = new Uint8Array(payload.length + 1);
  out[0] = type;
  out.set(payload, 1);
  return out;
};

// つなぐたびに、互いの state vector を見せて足りない分だけを送り合う（ステップ4）。
// オフラインの間の変更は Y.Doc の中に残っているので、送信待ちの列は要らない
let ws;
function connect() {
  ws = new WebSocket(`ws://${location.host}`);
  ws.binaryType = "arraybuffer";
  ws.onopen = () => {
    ws.send(frame(SV, Y.encodeStateVector(ydoc)));
    if (awareness.getLocalState()?.cursor) sendCursor();
  };
  ws.onmessage = (e) => {
    const buf = new Uint8Array(e.data);
    if (buf[0] === SV) {
      ws.send(frame(DOC, Y.encodeStateAsUpdate(ydoc, buf.subarray(1))));
    } else if (buf[0] === DOC) {
      Y.applyUpdate(ydoc, buf.subarray(1), "remote");
      status.textContent = `接続済み（${name}）`;
    } else {
      applyAwarenessUpdate(awareness, buf.subarray(1), "remote");
    }
  };
}
connect();
document.getElementById("offline").addEventListener("change", (e) => {
  if (e.target.checked) {
    ws.close();
    status.textContent = `オフライン（${name}）`;
  } else connect();
});

// 手元の変更だけを送る（届いた更新を送り返すと、往復し続ける）
ydoc.on("update", (update, origin) => {
  if (origin !== "remote" && ws.readyState === 1) ws.send(frame(DOC, update));
});
awareness.on("update", ({ added, updated, removed }, origin) => {
  if (origin === "local" && ws.readyState === 1) {
    ws.send(frame(AWARENESS, encodeAwarenessUpdate(awareness, [...added, ...updated, ...removed])));
  }
  drawPeers();
});

// 打った分: 前の値との違い（先頭と末尾の共通部分を除いた真ん中）を、削除と挿入にする
ta.addEventListener("input", () => {
  const before = ytext.toString();
  const after = ta.value;
  let start = 0;
  while (start < before.length && start < after.length && before[start] === after[start]) start++;
  let end = 0;
  while (
    end < before.length - start &&
    end < after.length - start &&
    before[before.length - 1 - end] === after[after.length - 1 - end]
  )
    end++;
  ydoc.transact(() => {
    ytext.delete(start, before.length - start - end);
    ytext.insert(start, after.slice(start, after.length - end));
  }, "local");
  sendCursor();
});

// 届いた分: 当てる直前に、自分のカーソルを「左隣の文字」に結び付けておき（assoc=-1）、当てた後に戻す。
// 位置の数（index）でずらすと、相手の文字がちょうどカーソルの位置に入った時に、カーソルが相手の文字の後ろへ行く
const CARET_MODE = new URLSearchParams(location.search).get("caret") ?? "rel";
let saved = null;
ydoc.on("beforeTransaction", (tx) => {
  if (tx.origin !== "remote") return;
  saved = [ta.selectionStart, ta.selectionEnd].map((i) => Y.createRelativePositionFromTypeIndex(ytext, i, -1));
});
ytext.observe((event, tx) => {
  if (tx.origin === "local") return;
  let [s, e] = [ta.selectionStart, ta.selectionEnd];
  if (CARET_MODE === "rel") {
    [s, e] = saved.map((rel) => Y.createAbsolutePositionFromRelativePosition(rel, ydoc).index);
  } else {
    // 比べる用（caret=index）: 変化（delta）で位置の数をずらす。同じ位置に入った文字はカーソルの前に置く
    let index = 0;
    for (const d of event.delta) {
      if (d.retain) index += d.retain;
      else if (d.insert) {
        const n = d.insert.length;
        if (s >= index) s += n;
        if (e >= index) e += n;
        index += n;
      } else if (d.delete) {
        s = s > index ? Math.max(index, s - d.delete) : s;
        e = e > index ? Math.max(index, e - d.delete) : e;
      }
    }
  }
  ta.value = ytext.toString();
  ta.setSelectionRange(s, e);
  drawPeers();
});

// プレゼンス: カーソルを「どの文字の直後か」（相対位置）で配る。相手の文字が増えても指す所がずれない
function sendCursor() {
  const rel = Y.createRelativePositionFromTypeIndex(ytext, ta.selectionStart);
  awareness.setLocalStateField("cursor", { name, at: Y.relativePositionToJSON(rel) });
}
for (const ev of ["focus", "click", "keyup"]) ta.addEventListener(ev, sendCursor);

function drawPeers() {
  const text = ytext.toString();
  const lines = [];
  for (const [id, state] of awareness.getStates()) {
    if (id === ydoc.clientID || !state.cursor) continue;
    const abs = Y.createAbsolutePositionFromRelativePosition(Y.createRelativePositionFromJSON(state.cursor.at), ydoc);
    if (!abs) continue;
    const head = text.slice(0, abs.index).split("\n");
    lines.push(`◀ ${state.cursor.name} が ${head.length} 行目の ${head.at(-1).length} 文字目`);
  }
  peersEl.textContent = lines.join(" / ");
}
