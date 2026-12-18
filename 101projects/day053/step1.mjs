// path は ES では keyword（語に切らない）、Loki では structured metadata（本文でない）なので、どちらも項目を指定して探す
// ステップ1: SNS の api に 100 リクエスト送り、ES と Loki の両方で読めるか、検索に出るまでの時間を測る
const API = 'http://127.0.0.1:8101';
const ES = 'http://127.0.0.1:9253';
const LOKI = 'http://127.0.0.1:3153';
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

async function esCount(marker) {
  const res = await fetch(`${ES}/logs-*/_search?size=0&ignore_unavailable=true`, {
    method: 'POST',
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify({ track_total_hits: true, query: { prefix: { 'attributes.path': `/${marker}` } } }),
  });
  const json = await res.json();
  return json.hits?.total?.value ?? 0;
}

async function lokiCount(marker) {
  const now = Date.now();
  const q = new URLSearchParams({
    query: `{service_name="api"} | path=~"/${marker}.*"`,
    start: String((now - 300_000) * 1e6),
    end: String((now + 5_000) * 1e6),
    limit: '1000',
  });
  const res = await fetch(`${LOKI}/loki/api/v1/query_range?${q}`);
  const json = await res.json();
  return (json.data?.result ?? []).reduce((n, s) => n + s.values.length, 0);
}

async function waitFor(fn, want, t0) {
  while (Date.now() - t0 < 30_000) {
    if ((await fn()) >= want) return Date.now() - t0;
    await sleep(50);
  }
  return null;
}

// 1行ずつ、送ってから検索に出るまで
const delays = [];
for (let i = 0; i < 5; i++) {
  const marker = `lab53one${Date.now()}`;
  const t0 = Date.now();
  await fetch(`${API}/${marker}`);
  const [es, loki] = await Promise.all([waitFor(() => esCount(marker), 1, t0), waitFor(() => lokiCount(marker), 1, t0)]);
  delays.push({ es, loki });
  await sleep(1300);
}
console.table(delays);

// 100 行が欠けずに届くか
const marker = `lab53hundred${Date.now()}`;
for (let i = 0; i < 100; i++) await fetch(`${API}/${marker}/${i}`);
await sleep(5000);
console.log('marker', marker, 'ES', await esCount(marker), 'Loki', await lokiCount(marker));
