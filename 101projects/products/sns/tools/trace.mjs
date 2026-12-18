// day26 で作った道具。Tempo からトレースを取り、スパンを木の形で出す（Grafana を開かずに確かめる用）
//   node tools/trace.mjs <trace_id>          … そのトレース
//   node tools/trace.mjs '{TraceQL}' [件数]   … 直近1時間で当てはまる最新のトレース（既定1件）
//   SUMMARY=1 を付けると、木の代わりに、web から Go への fetch の数と段の数（重ならない呼び出しのまとまり）だけ出す。
//   段は Go の入口のスパンで数える（Next.js のスパンの時刻は 1ms 単位に丸められていて、続けて呼んだものが重なって見える）
// 列: 始まり（トレースの最初から ms）・長さ ms・サービス・名前・主な属性
const TEMPO = process.env.TEMPO ?? "http://127.0.0.1:3200";
const arg = process.argv[2] ?? "{}";
const n = Number(process.argv[3] ?? 1);

async function ids() {
  if (/^[0-9a-f]{16,32}$/.test(arg)) return [arg];
  // 送ってから検索に出るまで 5〜20 秒かかるので、SINCE 秒（既定 3600）より後のものが出るまで 30 秒待つ
  const since = Math.floor(Date.now() / 1000) - Number(process.env.SINCE ?? 3600);
  for (let i = 0; i < 15; i++) {
    const end = Math.floor(Date.now() / 1000);
    const q = new URLSearchParams({ q: arg, start: String(since - 60), end: String(end + 1), limit: "100" });
    const res = await fetch(`${TEMPO}/api/search?${q}`);
    if (!res.ok) throw new Error(`${res.status} ${await res.text()}`);
    const r = await res.json();
    // Tempo の start での絞り込みは粗い（前のトレースも返る）ので、始まりの時刻でも絞る
    const found = (r.traces ?? []).filter((t) => BigInt(t.startTimeUnixNano) >= BigInt(since) * 1_000_000_000n).sort((a, b) => Number(BigInt(b.startTimeUnixNano) - BigInt(a.startTimeUnixNano))).slice(0, n);
    if (found.length) return found.map((t) => t.traceID);
    await new Promise((ok) => setTimeout(ok, 2000));
  }
  return [];
}

const SHOW = ["http.response.status_code", "http.request.method", "url.full", "db.query.text", "db.operation.name", "error", "next.span_type"];
const val = (v) => v.stringValue ?? v.intValue ?? v.boolValue ?? v.doubleValue ?? JSON.stringify(v);

for (const id of await ids()) {
  const t = await (await fetch(`${TEMPO}/api/traces/${id}`)).json();
  const spans = [];
  for (const b of t.batches ?? t.resourceSpans ?? []) {
    const svc = val(b.resource.attributes.find((a) => a.key === "service.name").value);
    for (const ss of b.scopeSpans ?? b.instrumentationLibrarySpans ?? [])
      for (const s of ss.spans) spans.push({ ...s, svc, id: s.spanId, parent: s.parentSpanId ?? "" });
  }
  const b64hex = (x) => (x && !/^[0-9a-f]+$/.test(x) ? Buffer.from(x, "base64").toString("hex") : x);
  for (const s of spans) { s.id = b64hex(s.id); s.parent = b64hex(s.parent); }
  const byId = new Map(spans.map((s) => [s.id, s]));
  const t0 = Math.min(...spans.map((s) => Number(s.startTimeUnixNano)));
  const kids = new Map();
  for (const s of spans) {
    const p = byId.has(s.parent) ? s.parent : "";
    kids.set(p, [...(kids.get(p) ?? []), s]);
  }
  const root = kids.get("")?.[0];
  if (process.env.SUMMARY) {
    // 段: 始まりの順に並べ、それまでの段の終わりより後に始まったもので、新しい段にする
    const f = spans.filter((s) => s.svc === "web" && s.name.startsWith("fetch "));
    const g = spans.filter((s) => s.svc === "api" && s.kind?.includes("SERVER")).sort((a, b) => Number(a.startTimeUnixNano) - Number(b.startTimeUnixNano));
    let stages = 0, end = 0;
    for (const s of g) {
      if (Number(s.startTimeUnixNano) >= end) stages++;
      end = Math.max(end, Number(s.endTimeUnixNano));
    }
    const ms = (s) => (Number(s.endTimeUnixNano) - Number(s.startTimeUnixNano)) / 1e6;
    const inGo = g.reduce((a, s) => a + ms(s), 0);
    console.log(`${root?.name}  ${ms(root).toFixed(1)}ms  fetch=${f.length}  段=${stages}  Goの中の合計=${inGo.toFixed(1)}ms`);
    continue;
  }
  console.log(`trace ${id}  spans=${spans.length}`);
  const walk = (p, depth) => {
    for (const s of (kids.get(p) ?? []).sort((a, b) => Number(a.startTimeUnixNano) - Number(b.startTimeUnixNano))) {
      const start = ((Number(s.startTimeUnixNano) - t0) / 1e6).toFixed(1).padStart(7);
      const dur = ((Number(s.endTimeUnixNano) - Number(s.startTimeUnixNano)) / 1e6).toFixed(1).padStart(7);
      const attrs = (s.attributes ?? []).filter((a) => SHOW.includes(a.key)).map((a) => `${a.key}=${String(val(a.value)).replace(/\s+/g, " ").slice(0, 70)}`);
      const err = s.status?.code === 2 || s.status?.code === "STATUS_CODE_ERROR" ? " ERROR" : "";
      console.log(`${start} ${dur}  ${s.svc.padEnd(4)} ${"  ".repeat(depth)}${s.name}${err}  ${attrs.join(" ")}`);
      walk(s.id, depth + 1);
    }
  };
  walk("", 0);
}
