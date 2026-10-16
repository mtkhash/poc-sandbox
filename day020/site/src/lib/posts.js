// ビルドの時だけ動く。day19 の API を ?before= でたどり、全件を読む（ブラウザには届かないコード）
const API_URL = process.env.API_URL ?? 'http://api:3000';

export async function fetchAllPosts() {
  const all = [];
  const t0 = Date.now();
  let requests = 0;
  let before = null;
  do {
    const res = await fetch(`${API_URL}/api/posts${before ? `?before=${before}` : ''}`);
    if (!res.ok) throw new Error(`API ${res.status}`);   // 投げるとビルドが失敗する。current は付け替えないので、前の版を配り続ける
    requests++;
    const data = await res.json();
    all.push(...data.posts);
    before = data.next;
  } while (before);
  console.log(`fetched ${all.length} posts in ${requests} requests, ${Date.now() - t0}ms`);
  return all;
}
