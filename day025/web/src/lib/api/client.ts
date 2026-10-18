import "server-only";
import createClient from "openapi-fetch";
import type { components, paths } from "./schema";

export type Schemas = components["schemas"];
export type Problem = Schemas["Problem"];

// Go の API の場所。ブラウザには出さない（NEXT_PUBLIC_ を付けない。ブラウザが話す相手は Next.js だけ）
const baseUrl = process.env.GO_API_URL ?? "http://127.0.0.1:8101";

// goClient は、openapi.yaml から生成した型（schema.d.ts）で Go を呼ぶ。パス・パラメーター・本文・応答の形が型で決まる
export function goClient(accessToken?: string) {
  return createClient<paths>({
    baseUrl,
    headers: accessToken ? { Authorization: `Bearer ${accessToken}` } : {},
    cache: "no-store", // 人によって中身が違うので、fetch の結果を Next.js に作り置きさせない（作り置きはステップ5）
  });
}
