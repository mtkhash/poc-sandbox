import { registerOTel } from "@vercel/otel";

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
