import "server-only";
import { context, propagation } from "@opentelemetry/api";
import createClient from "openapi-fetch";
import { GO_URL, goFetch } from "./go-fetch";
import type { components, paths } from "./schema";

export type Schemas = components["schemas"];
export type Problem = Schemas["Problem"];

// Go の API の場所。ブラウザには出さない（NEXT_PUBLIC_ を付けない。ブラウザが話す相手は Next.js だけ）
const baseUrl = GO_URL;

// 配列のクエリの並べ方。仕様の Ids は explode: false（ids=a,b）だが、生成した型は string[] という形しか持たず、
// openapi-fetch は既定で ids=a&ids=b と繰り返して送り、Go が 400 を返した（ステップ4）。並べ方は型に入らないので、ここで合わせる
export const QUERY = { array: { style: "form", explode: false } } as const;

// goClient は、openapi.yaml から生成した型（schema.d.ts）で Go を呼ぶ。パス・パラメーター・本文・応答の形が型で決まる
export function goClient(accessToken?: string) {
  const go = createClient<paths>({
    baseUrl,
    headers: accessToken ? { Authorization: `Bearer ${accessToken}` } : {},
    cache: "no-store", // 人によって中身が違うので、fetch の結果を Next.js に作り置きさせない（作り置きはステップ5）
    querySerializer: QUERY,
    fetch: goFetch, // BFF の証明を付ける（day76 ステップ5）
  });
  // 記録しないと決めたリクエストでも、traceparent（記録しない印の -00 付き）を Go に渡す（day26 ステップ5）。
  // @vercel/otel の fetch の計装は、記録しない時は何も付けずに送り、Go が別の trace_id で始めて、ログを突き合わせられなかった。
  // 記録する時は、この後で fetch の計装が自分のスパンを親にして付け直す
  go.use({
    onRequest({ request }) {
      propagation.inject(context.active(), request.headers, { set: (h, k, v) => h.set(k, v) });
    },
  });
  return go;
}
