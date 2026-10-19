import { trace } from "@opentelemetry/api";
import { registerOTel } from "@vercel/otel";
import type { Instrumentation } from "next";

// Next.js がサーバーの起動時に1回呼ぶ（ステップ2）。送り先は OTEL_EXPORTER_OTLP_ENDPOINT（なければ送らない）
export async function register() {
  // pg（BFF のセッションの表）の計装は Node.js の中だけで読み込む（Edge の実行環境には pg がない）
  const extra =
    process.env.NEXT_RUNTIME === "nodejs"
      ? [new (await import("@opentelemetry/instrumentation-pg")).PgInstrumentation()]
      : [];
  registerOTel({
    serviceName: "web",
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
