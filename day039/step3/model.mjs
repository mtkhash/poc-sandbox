// 「消す×書く」の結果が、文書の持ち方で変わるか（day39 ステップ3）。ブラウザなし。
// A が2段落目を消し、同時に B が2段落目の末尾に打つ。更新を交換する順を入れ替えても同じかも見る。
import * as Y from "yjs";

function pair(seed) {
  const a = new Y.Doc();
  seed(a);
  const b = new Y.Doc();
  Y.applyUpdate(b, Y.encodeStateAsUpdate(a));
  return [a, b];
}

function exchange(a, b, aFirst) {
  // 互いに相手の持っていない分だけを送る（state vector との差）
  const ua = Y.encodeStateAsUpdate(a, Y.encodeStateVector(b));
  const ub = Y.encodeStateAsUpdate(b, Y.encodeStateVector(a));
  if (aFirst) {
    Y.applyUpdate(b, ua);
    Y.applyUpdate(a, ub);
  } else {
    Y.applyUpdate(a, ub);
    Y.applyUpdate(b, ua);
  }
}

for (const aFirst of [true, false]) {
  // 持ち方1: 1本の Y.Text（段落は改行で区切る）
  {
    const [a, b] = pair((d) => d.getText("t").insert(0, "top\nmiddle\nend"));
    a.getText("t").delete(4, "middle\n".length);
    b.getText("t").insert(4 + "middle".length, "bbb");
    exchange(a, b, aFirst);
    console.log(`Y.Text（${aFirst ? "A" : "B"} の更新が先）: A=${JSON.stringify(a.getText("t").toString())} B=${JSON.stringify(b.getText("t").toString())}`);
  }
  // 持ち方2: 段落ごとの Y.Text を Y.Array に並べる
  {
    const [a, b] = pair((d) => {
      d.getArray("p").push(["top", "middle", "end"].map((s) => new Y.Text(s)));
    });
    a.getArray("p").delete(1, 1);
    b.getArray("p").get(1).insert("middle".length, "bbb");
    exchange(a, b, aFirst);
    const show = (d) => JSON.stringify(d.getArray("p").toArray().map((t) => t.toString()));
    console.log(`Y.Array<Y.Text>（${aFirst ? "A" : "B"} の更新が先）: A=${show(a)} B=${show(b)}`);
  }
}
