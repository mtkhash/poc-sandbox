// day26: Tempo からトレースを取り、スパンを木の形で出す（Grafana を開かずに確かめる用）
//   node e2e/trace.mjs <trace_id>          … そのトレース
//   node e2e/trace.mjs '{TraceQL}' [件数]   … 直近1時間で当てはまる最新のトレース（既定1件）
// 列: 始まり（トレースの最初から ms）・長さ ms・サービス・名前・主な属性
const TEMPO = process.env.TEMPO ?? "http://127.0.0.1:3200";
const arg = process.argv[2] ?? "{}";
const n = Number(process.argv[3] ?? 1);

async function ids() {
  if (/^[0-9a-f]{32}$/.test(arg)) return [arg];
  const end = Math.floor(Date.now() / 1000);
  const q = new URLSearchParams({ q: arg, start: String(end - 3600), end: String(end), limit: "100" });
  const r = await (await fetch(`${TEMPO}/api/search?${q}`)).json();
  return (r.traces ?? []).sort((a, b) => Number(b.startTimeUnixNano) - Number(a.startTimeUnixNano)).slice(0, n).map((t) => t.traceID);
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
