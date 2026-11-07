// 決まった乱数で同じログを作る。同じ seed なら ES にも Loki にも同じ行が入る
export const SERVICES = [['api', 45], ['web', 30], ['worker', 15], ['auth', 7], ['mailer', 3]];
const ERRORS = ['context deadline exceeded', 'connection refused', 'no such host', 'unexpected EOF', 'too many clients'];
const ROUTES = ['/timeline', '/posts/:id', '/users/:id', '/users/:id/follow', '/login', '/logout', '/search', '/notifications', '/settings', '/v1/posts'];

export function rng(seed) {
  let s = seed >>> 0;
  return () => { // mulberry32
    s = (s + 0x6d2b79f5) >>> 0;
    let t = s;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

const hex = (r, n) => { let h = ''; while (h.length < n) h += Math.floor(r() * 0x100000000).toString(16).padStart(8, '0'); return h.slice(0, n); };

function pickService(r) {
  let x = r() * 100;
  for (const [name, w] of SERVICES) { if ((x -= w) < 0) return name; }
  return 'api';
}

// i 行目の1行。needles は step3 で探す「稀な行」
export function makeLine(r, i, start, stepMs) {
  const service = pickService(r);
  const x = r();
  const level = x < 0.02 ? 'ERROR' : x < 0.10 ? 'WARN' : 'INFO';
  const status = level === 'ERROR' ? 500 + Math.floor(r() * 4) : level === 'WARN' ? 400 + Math.floor(r() * 30) : 200;
  const route = ROUTES[Math.floor(r() * ROUTES.length)];
  const path = route.replace(':id', String(Math.floor(r() * 100000)));
  const method = route === '/login' || route === '/logout' ? 'POST' : 'GET';
  const user_id = `u${String(Math.floor(r() * 10000)).padStart(6, '0')}`;
  const duration_ms = Math.floor(-Math.log(1 - r()) * 40);
  const needle = i % 100000 === 12345; // 100 万行に 10 行
  const err = needle ? 'pool exhausted shard-7' : level === 'ERROR' ? ERRORS[Math.floor(r() * ERRORS.length)] : '';
  const body = `${method} ${path} ${status} ${duration_ms}ms${err ? ` error="${err}"` : ''}`;
  return { ts: start + i * stepMs, service, level, body, method, route, path, status, user_id, duration_ms, trace_id: hex(r, 32), span_id: hex(r, 16) };
}

const SEV = { INFO: 9, WARN: 13, ERROR: 17 };
const attr = (key, v) => ({ key, value: typeof v === 'number' ? { intValue: String(v) } : { stringValue: v } });

// OTLP/JSON。Collector に POST する形。サービスごとに resourceLogs を分ける
export function toOtlp(lines) {
  const by = new Map();
  // ステップ4: CARD=1 で user_id を service.namespace（Loki の既定のラベル）に入れ、束を利用者の数だけ増やす
  const key = (l) => process.env.CARD ? `${l.service}|${l.user_id}` : l.service;
  for (const l of lines) (by.get(key(l)) ?? by.set(key(l), []).get(key(l))).push(l);
  return { resourceLogs: [...by].map(([k, ls]) => ({
    resource: { attributes: [attr('service.name', `${process.env.SVC ?? ''}${ls[0].service}`), ...(process.env.CARD ? [attr('service.namespace', ls[0].user_id)] : []), ...(process.env.DATASET ? [attr('data_stream.dataset', process.env.DATASET)] : [])] },
    scopeLogs: [{ scope: { name: 'day53' }, logRecords: ls.map((l) => ({
      timeUnixNano: `${Math.floor(l.ts)}000000`,
      severityNumber: SEV[l.level], severityText: l.level,
      body: { stringValue: l.body },
      traceId: l.trace_id, spanId: l.span_id,
      attributes: [attr('http.method', l.method), attr('http.route', l.route), attr('url.path', l.path), attr('http.status', l.status), attr('user_id', l.user_id), attr('duration_ms', l.duration_ms)],
    })) }],
  })) };
}
