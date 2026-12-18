// Yjs の更新と文書の中身・大きさを覗く（day39 ステップ5）。ブラウザなし。
// 使い方: node step5/format.mjs
import * as Y from "yjs";

const hex = (u) => Buffer.from(u).toString("hex").replace(/(..)/g, "$1 ").trim();
const size = (doc) => Y.encodeStateAsUpdate(doc).length;
const id = (x) => (x ? `(${x.client},${x.clock})` : "-");

// 1. 1打ち分の更新: clientID=1 が "top" を書いた文書に、clientID=2 が末尾へ "a" を足す
{
  const a = new Y.Doc();
  a.clientID = 1;
  a.getText("memo").insert(0, "top");
  const b = new Y.Doc();
  b.clientID = 2;
  Y.applyUpdate(b, Y.encodeStateAsUpdate(a));
  const updates = [];
  b.on("update", (u) => updates.push(u));
  b.getText("memo").insert(3, "a");
  b.getText("memo").insert(4, "a");
  b.getText("memo").delete(0, 1);
  for (const [label, u] of [["1打ち目 a", updates[0]], ["2打ち目 a", updates[1]], ["t を消す", updates[2]]]) {
    const { structs, ds } = Y.decodeUpdate(u);
    const s = structs.map((x) => `id=${id(x.id)} 左=${id(x.origin)} 右=${id(x.rightOrigin)} 中身=${JSON.stringify(x.content?.str)}`);
    const d = [...ds.clients].map(([c, rs]) => rs.map((r) => `client ${c} の ${r.clock}〜${r.clock + r.len - 1}`));
    console.log(`${label}: ${u.length}B [${hex(u)}]\n  文字: ${s.join(" / ") || "なし"}  消した範囲: ${d.flat().join(", ") || "なし"}`);
  }
}

// 2. 打って消すのを繰り返す: 最後に残るのは 100 文字。打ち方 3 つ × GC あり（既定）・なし
const patterns = {
  // 同じ位置に打ち続ける（前の文字の左に入る）→ 1文字ずつ別の塊
  同じ位置に打つ: (t) => {
    for (let i = 0; i < 10; i++) t.insert(50, "y");
    for (let i = 0; i < 10; i++) t.delete(50, 1);
  },
  // 右へ打ち進めて、末尾から Backspace → 続きの塊になる
  右へ打ち進める: (t) => {
    for (let i = 0; i < 10; i++) t.insert(50 + i, "y");
    for (let i = 9; i >= 0; i--) t.delete(50 + i, 1);
  },
  // 10 文字を一度に貼って、一度に消す
  貼って消す: (t) => {
    t.insert(50, "y".repeat(10));
    t.delete(50, 10);
  },
};
console.log("\n打って消すのを繰り返した後の文書（残るのは 100 文字、各 10 文字 × 回数）");
for (const [name, round] of Object.entries(patterns)) {
  for (const rounds of [100, 1000]) {
    const row = [];
    for (const gc of [true, false]) {
      const doc = new Y.Doc({ gc });
      const t = doc.getText("memo");
      t.insert(0, "x".repeat(100));
      for (let r = 0; r < rounds; r++) round(t);
      row.push(size(doc));
    }
    console.log(`  ${name} ${rounds * 10} 文字: GC あり ${row[0]}B / GC なし ${row[1]}B`);
  }
}

// 3. 2人の 40 文字が1文字ずつ混ざった時と、ひと続きの時（ステップ3の 2 つのカーソルの扱い）
console.log("\n2人で 20 文字ずつ");
for (const mode of ["ひと続き", "1文字ずつ混ざる"]) {
  const a = new Y.Doc();
  const b = new Y.Doc();
  const sync = () => {
    Y.applyUpdate(b, Y.encodeStateAsUpdate(a, Y.encodeStateVector(b)));
    Y.applyUpdate(a, Y.encodeStateAsUpdate(b, Y.encodeStateVector(a)));
  };
  for (let i = 0; i < 20; i++) {
    if (mode === "ひと続き") {
      a.getText("memo").insert(i, "a");
      b.getText("memo").insert(b.getText("memo").length, "b");
    } else {
      a.getText("memo").insert(a.getText("memo").length, "a");
      sync();
      b.getText("memo").insert(b.getText("memo").length, "b");
      sync();
    }
  }
  sync();
  const items = Y.decodeUpdate(Y.encodeStateAsUpdate(a)).structs.length;
  console.log(`  ${mode}: ${JSON.stringify(a.getText("memo").toString())} ${size(a)}B 塊 ${items} 個`);
}

// 4. 大きな文書を読み込む時間: 1 万文字を 1 文字ずつ打ち、そのうち半分を消した
{
  const doc = new Y.Doc();
  const t = doc.getText("memo");
  for (let i = 0; i < 10000; i++) t.insert(Math.floor(Math.random() * (t.length + 1)), "z");
  for (let i = 0; i < 5000; i++) t.delete(Math.floor(Math.random() * t.length), 1);
  const u = Y.encodeStateAsUpdate(doc);
  const t0 = performance.now();
  const copy = new Y.Doc();
  Y.applyUpdate(copy, u);
  const ms = performance.now() - t0;
  const items = Y.decodeUpdate(u).structs.length;
  console.log(
    `\n1 万文字を散らばった位置に打ち、5000 文字を消した: 残り ${copy.getText("memo").length} 文字 ${u.length}B 塊 ${items} 個 読み込み ${ms.toFixed(1)}ms`,
  );
}
