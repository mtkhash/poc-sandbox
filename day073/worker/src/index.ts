// day73: Cloud Run（../run/main.go）と同じ口を持つ Worker。
// isolate の ID と「この isolate で何回目か」を返し、冷えた起動（ステップ2）と置き場所（ステップ3）を見分ける。

export interface Env {
  VERSION: string;
  ORIGIN: string; // 東京の Cloud Run の URL（ステップ3。デプロイの時に --var で渡す）
  DB: D1Database; // ステップ4
  KV: KVNamespace; // ステップ4
  LAB_TOKEN: string; // 書き込みの口の鍵（wrangler secret put LAB_TOKEN）
}

// ステップ5: 純粋な計算を n 回（CPU 時間の上限を見る）。run/main.go の spin と同じ式
export function spin(n: number): number {
  let x = 2166136261;
  for (let i = 0; i < n; i++) x = Math.imul(x ^ (i & 0xff), 16777619) >>> 0;
  return x;
}

// グローバルの変数は isolate が生きている間だけ残る。
// グローバルの場所では乱数を作れないので、最初のリクエストで決める。
let isolateId = "";
let hits = 0;

export default {
  async fetch(req: Request, env: Env): Promise<Response> {
    const url = new URL(req.url);
    if (!isolateId) isolateId = crypto.randomUUID().slice(0, 8);
    hits++;

    if (url.pathname === "/") {
      // ?hold=ms だけ待ってから返す（ステップ2: Cloud Run と同じ条件にするため）
      const hold = Number(url.searchParams.get("hold") ?? 0);
      if (hold > 0) await new Promise((r) => setTimeout(r, hold));
      const cf = req.cf as { colo?: string; country?: string } | undefined;
      return Response.json({
        runtime: "workers",
        version: env.VERSION,
        where: cf?.colo ?? "?",
        country: cf?.country ?? "?",
        instance: isolateId,
        hits,
      });
    }
    // /origin?n=3: 東京の Cloud Run を n 回続けて呼ぶ（東京にある DB の代わり。ステップ3）
    if (url.pathname === "/origin") {
      const n = Number(url.searchParams.get("n") ?? 3);
      // Worker が実際に動いている拠点は、外へ出るリクエストの出口で分かる（cf.colo は入口の拠点）
      const trace = await (await fetch("https://www.cloudflare.com/cdn-cgi/trace")).text();
      const ran = /colo=(\w+)/.exec(trace)?.[1] ?? "?";
      const each: number[] = [];
      for (let i = 0; i < n; i++) {
        const t = performance.now();
        await (await fetch(env.ORIGIN + "/")).text();
        each.push(Math.round(performance.now() - t));
      }
      const cf = req.cf as { colo?: string } | undefined;
      return Response.json({ entry: cf?.colo, ran, each });
    }
    if (url.pathname === "/cpu") {
      const n = Number(url.searchParams.get("n") ?? 0);
      return Response.json({ n, x: spin(n), instance: isolateId, hits });
    }
    // ステップ4: D1 と KV を1回ずつ読む。Worker の中で測った時間（ms）も返す
    if (url.pathname === "/d1") {
      const t = performance.now();
      const row = await env.DB.prepare("select v from kv where k = ?").bind(url.searchParams.get("key") ?? "a").first<{ v: string }>();
      return Response.json({ val: row?.v ?? null, ms: Math.round(performance.now() - t), colo: (req.cf as { colo?: string })?.colo });
    }
    if (url.pathname === "/kv") {
      const t = performance.now();
      const val = await env.KV.get(url.searchParams.get("key") ?? "a");
      return Response.json({ val, ms: Math.round(performance.now() - t), colo: (req.cf as { colo?: string })?.colo });
    }
    // 書き込みは鍵（x-lab-token）が合う時だけ（無料枠の書き込みは KV が1日1,000回）
    if (url.pathname === "/kv/put" && req.method === "POST") {
      if (!env.LAB_TOKEN || req.headers.get("x-lab-token") !== env.LAB_TOKEN) return new Response("forbidden", { status: 403 });
      const t = performance.now();
      await env.KV.put(url.searchParams.get("key") ?? "a", url.searchParams.get("val") ?? "");
      return Response.json({ ms: Math.round(performance.now() - t), colo: (req.cf as { colo?: string })?.colo });
    }
    return new Response("not found", { status: 404 });
  },
} satisfies ExportedHandler<Env>;
