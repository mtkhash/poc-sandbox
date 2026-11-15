import { trace, type TextMapPropagator } from "@opentelemetry/api";
import { W3CTraceContextPropagator } from "@opentelemetry/core";
import { registerOTel } from "@vercel/otel";
import type { Instrumentation } from "next";

// 外から来た traceparent は使わず、送る時だけ付ける（ステップ5）。BFF はブラウザとの境目なので、受け取ると、
// 利用者が trace_id を選べ（別のリクエストを1本のトレースに混ぜられる）、親に従うサンプラーなら記録するかどうかも選べる。
// 代わりに、Go からの知らせ（/api/revalidate）も BFF の側で新しいトレースになる
const w3c = new W3CTraceContextPropagator();
const outboundOnly: TextMapPropagator = {
  inject: (ctx, carrier, setter) => w3c.inject(ctx, carrier, setter),
  extract: (ctx) => ctx,
  fields: () => w3c.fields(),
};

// Next.js がサーバーの起動時に1回呼ぶ（ステップ2）。送り先は OTEL_EXPORTER_OTLP_ENDPOINT（なければ送らない）。
// 記録するかどうか（サンプリング）は、入口のここで決め、Go は親に従う（ステップ5）。@vercel/otel の既定は always_on
export async function register() {
  if (process.env.NEXT_RUNTIME === "nodejs" && process.env.LAB_WEB_SHUTDOWN !== "plain") await closeKeepAliveOnSigterm();
  // pg（BFF のセッションの表）の計装は Node.js の中だけで読み込む（Edge の実行環境には pg がない）
  const extra =
    process.env.NEXT_RUNTIME === "nodejs"
      ? [new (await import("@opentelemetry/instrumentation-pg")).PgInstrumentation()]
      : [];
  registerOTel({
    serviceName: "web",
    propagators: [outboundOnly],
    instrumentations: ["fetch", ...extra],
    instrumentationConfig: {
      fetch: {
        // fetch に traceparent を付ける相手。@vercel/otel の既定は Vercel のデプロイの URL だけで、
        // 付けないと Go のスパンが別のトレースになった。Go の API にだけ付ける（外のサービスにトレースの ID を渡さない）
        propagateContextUrls: [process.env.GO_API_URL ?? "http://127.0.0.1:8101"],
      },
    },
  });
}

// onRequestError は、サーバーで描画・Route Handler・Server Action が失敗した時に Next.js が呼ぶ（ステップ4）。
// 画面に出る問い合わせ番号（digest）と trace_id を1行のログに並べ、スパンにも digest を付ける。
// digest から、ログでも Tempo の検索（{span.error.digest="…"}）でも、そのトレースにたどり着ける
export const onRequestError: Instrumentation.onRequestError = (err, request, context) => {
  const digest = typeof err === "object" && err !== null && "digest" in err ? String(err.digest) : undefined;
  const span = trace.getActiveSpan();
  if (digest) span?.setAttribute("error.digest", digest);
  console.error(JSON.stringify({
    level: "ERROR",
    msg: "request error",
    digest,
    trace_id: span?.spanContext().traceId,
    method: request.method,
    route: context.routePath,
    kind: context.routeType,
    err: err instanceof Error ? err.message : String(err),
  }));
};

// 止める時に、使い回しの接続も閉じさせる（day59 ステップ3）。
// Next.js の server.js は SIGTERM で server.close() を呼ぶ。Node.js の close は待ち受けを閉じ、その時に空いている接続だけを閉じる。
// edge（nginx 1.29.8）は keepalive を書かなくても web への接続を使い回し（1本で 6〜9 回）、Connection の見出しも付けない。
// 負荷の間は接続が空かないので、閉じた後も古い接続で新しい要求を受け続け、stop_grace_period（10 秒）で SIGKILL された。
// SIGTERM の後の応答に Connection: close を付け、返し終えた接続から閉じさせる（edge は次の要求を、新しい接続＝隣の台に送る）。
// Next.js は http.Server を外に出さないので、request の受け口（emit）を包む。LAB_WEB_SHUTDOWN=plain で付けない
async function closeKeepAliveOnSigterm() {
  const http = await import("node:http");
  const KEY = Symbol.for("sns.web.closing");
  const g = globalThis as typeof globalThis & { [KEY]?: { closing: boolean } };
  if (g[KEY]) return;
  const state: { closing: boolean } = { closing: false };
  g[KEY] = state;
  process.on("SIGTERM", () => {
    state.closing = true;
  });
  const emit = http.Server.prototype.emit as (this: unknown, ev: string, ...a: unknown[]) => boolean;
  http.Server.prototype.emit = function (this: unknown, ev: string, ...a: unknown[]) {
    if (state.closing && ev === "request") (a[1] as import("node:http").ServerResponse).setHeader("Connection", "close");
    return emit.call(this, ev, ...a);
  } as typeof http.Server.prototype.emit;
}
