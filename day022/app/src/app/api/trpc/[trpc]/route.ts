import { fetchRequestHandler } from "@trpc/server/adapters/fetch";
import { type NextRequest } from "next/server";

import { appRouter } from "~/server/api/root";
import { createTRPCContext } from "~/server/api/trpc";
import { MAX_BATCH } from "~/trpc/limits";

/**
 * This wraps the `createTRPCContext` helper and provides the required context for the tRPC API when
 * handling a HTTP request (e.g. when you make requests from Client Components).
 */
const createContext = async (req: NextRequest) => {
  return createTRPCContext({
    headers: req.headers,
  });
};

// 本文の上限。fetch のアダプター（Next.js が使う）には maxBodySize がなく、20MB の JSON も読み切ってから zod が断った
const MAX_BODY = 64 * 1024;

const handler = async (req: NextRequest) => {
  if (req.method === "POST") {
    // CSRF: tRPC は JSON 以外（text/plain・urlencoded）を 415 で断り、CORS の許可も出さないので、今は別のサイトから書けない。
    // ただ Origin は見ていない（CORS を開ける・FormData を受ける手続きを足すと穴が開く）。day21 の Server Action と同じく Origin と Host を比べる
    const origin = req.headers.get("origin");
    const host = req.headers.get("x-forwarded-host") ?? req.headers.get("host");
    // Origin のない POST（curl・サーバーから）は通す。ブラウザは別のオリジンからの POST に必ず付ける。
    // サンドボックスの iframe などは "null" を送るので、URL として読めない値も止める
    if (origin && URL.parse(origin)?.host !== host) return new Response("Forbidden", { status: 403 });
    // Content-Length のない送り方（chunked）は、ここでは止まらない
    if (Number(req.headers.get("content-length") ?? 0) > MAX_BODY) return new Response("Payload Too Large", { status: 413 });
  }
  return fetchRequestHandler({
    endpoint: "/api/trpc",
    req,
    router: appRouter,
    maxBatchSize: MAX_BATCH, // trpc/limits.ts
    createContext: () => createContext(req),
    // 雛形は開発の時だけログに出していた。本番でも、ブラウザに返さない中身をここに残す
    onError: ({ path, error }) => {
      if (error.code === "INTERNAL_SERVER_ERROR") console.error(`tRPC failed on ${path ?? "<no-path>"}:`, error.cause ?? error);
    },
  });
};

export { handler as GET, handler as POST };
