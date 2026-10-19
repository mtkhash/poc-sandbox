// day26 ステップ5: 直近 SINCE 秒（既定 600）のトレースの全部の属性（リソース・スパン・イベント）と Loki のログから、
// 載ってはいけない値を探す。node e2e/scan.mjs '<JSON: 探す値の組>'（sensitive.mjs の出力）
const TEMPO = "http://127.0.0.1:3200";
const secrets = Object.entries(JSON.parse(process.argv[2] ?? "{}")).filter(([k]) => k !== "name");
const patterns = [...secrets.map(([k, v]) => [k, v]), ["Bearer", "Bearer "], ["JWT", "eyJ"], ["cookie", /cookie/i], ["authorization", /authorization/i], ["password", /password/i]];
const end = Math.floor(Date.now() / 1000), start = end - Number(process.env.SINCE ?? 600);

const q = new URLSearchParams({ q: "{}", start: String(start), end: String(end), limit: "1000", spss: "1" });
const ids = ((await (await fetch(`${TEMPO}/api/search?${q}`)).json()).traces ?? []).map((t) => t.traceID);
const hits = new Map();
const keys = new Set();
let spans = 0;
for (const id of ids) {
  const t = await (await fetch(`${TEMPO}/api/traces/${id}`)).json();
  for (const b of t.batches ?? []) {
    const svc = b.resource.attributes.find((a) => a.key === "service.name")?.value.stringValue;
    const attrs = [...b.resource.attributes.map((a) => ["resource", a])];
    for (const ss of b.scopeSpans ?? []) for (const s of ss.spans) {
      spans++;
      attrs.push(["name", { key: "span.name", value: { stringValue: s.name } }]);
      for (const a of s.attributes ?? []) attrs.push([s.name, a]);
      for (const e of s.events ?? []) for (const a of e.attributes ?? []) attrs.push([`${s.name} event`, a]);
    }
    for (const [where, a] of attrs) {
      keys.add(`${svc} ${a.key}`);
      const text = `${a.key}=${JSON.stringify(a.value)}`;
      for (const [label, p] of patterns) {
        if (typeof p === "string" ? text.includes(p) : p.test(text)) {
          const k = `${label}: ${svc} ${where} ${text.slice(0, 160)}`;
          hits.set(k, (hits.get(k) ?? 0) + 1);
        }
      }
    }
  }
}
console.log(`traces=${ids.length} spans=${spans} 属性の種類=${keys.size}`);
for (const [k, n] of hits) console.log(`  ${n}x ${k}`);

// Loki（Go のログ）
const lq = new URLSearchParams({ query: '{service_name=~".+"}', start: `${start}000000000`, end: `${end}000000000`, limit: "5000" });
const res = await fetch(`http://127.0.0.1:3000/api/datasources/proxy/uid/loki/loki/api/v1/query_range?${lq}`);
const lines = res.ok ? (await res.json()).data.result.flatMap((r) => r.values.map((v) => JSON.stringify(r.stream) + v[1])) : [];
console.log(`loki lines=${lines.length}${res.ok ? "" : ` (${res.status})`}`);
for (const l of lines) for (const [label, p] of patterns) if (typeof p === "string" ? l.includes(p) : p.test(l)) console.log(`  ${label}: ${l.slice(0, 200)}`);
if (process.env.KEYS) console.log([...keys].sort().join("\n"));
