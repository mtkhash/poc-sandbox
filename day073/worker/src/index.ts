// day73: Cloud Run（../run/main.go）と同じ口を持つ Worker。
// isolate の ID と「この isolate で何回目か」を返し、冷えた起動（ステップ2）と置き場所（ステップ3）を見分ける。

export interface Env {
  VERSION: string;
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
    return new Response("not found", { status: 404 });
  },
} satisfies ExportedHandler<Env>;
