// /g/collect へのリクエストを記録する共通部分（day78）
import fs from "node:fs";
// 1つのリクエストの本文に複数のイベントが改行区切りで入ることがあるので、行ごとに分ける
export function recordCollect(context, t0) {
  const hits = [];
  context.on("request", (req) => {
    const u = new URL(req.url());
    if (!u.pathname.endsWith("/g/collect")) return;
    const q = Object.fromEntries(u.searchParams);
    const body = req.postData() || "";
    const lines = body ? body.split(/\r?\n/).filter(Boolean).map((l) => Object.fromEntries(new URLSearchParams(l))) : [];
    // クエリに en があればそれが1つ目のイベント。本文の行はそれぞれ別のイベント
    const events = [];
    if (q.en) events.push(q);
    // まとめて送る時、共通の値（dl・dt・sid など）はクエリに、イベントごとの値は本文の行に入る（ステップ4）
    const { en: _en, ...shared } = Object.fromEntries(Object.entries(q).filter(([k]) => !k.startsWith("ep.") && !k.startsWith("_et")));
    for (const l of lines) events.push({ ...shared, ...l });
    hits.push({ ms: Date.now() - t0(), method: req.method(), type: req.resourceType(), query: q, events });
  });
  return hits;
}

export function summarize(hits) {
  return hits.map((h, i) => ({
    "#": i + 1,
    ms: h.ms,
    method: h.method,
    type: h.type,
    events: h.events.map((e) => [e.en, e._fv && "_fv", e._ss && "_ss", e._nsi && "_nsi", e._et && `_et=${e._et}`].filter(Boolean).join(" ")).join(" | "),
  }));
}

// Chromium の netlog（--log-net-log）から /g/collect を読む。消えていくページから出た送信は
// Playwright の request のイベントに出ないので、こちらを正とする（day78 ステップ1）
export function readNetlog(file) {
  const text = fs.readFileSync(file, "utf8");
  const urls = [...new Set(text.match(/https:\/\/[a-z0-9.-]*google-analytics\.com\/g\/collect\?[^"]*/g) || [])];
  return urls
    .map((s) => Object.fromEntries(new URL(s).searchParams))
    .sort((a, b) => Number(a._s) - Number(b._s));
}
