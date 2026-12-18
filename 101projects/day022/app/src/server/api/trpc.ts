// tRPC のサーバー側の土台（create-t3-app の雛形から、開発時のわざとの遅延を外した）
import { initTRPC } from "@trpc/server";
import superjson from "superjson";
import { ZodError, z } from "zod";

import { db } from "~/server/db";

// 手続きが受け取る ctx。HTTP（/api/trpc）からも Server Component からも、この関数で作る
export const createTRPCContext = async (opts: { headers: Headers }) => {
  return {
    db,
    ...opts,
  };
};

const t = initTRPC.context<typeof createTRPCContext>().create({
  // JSON にない型（Date・BigInt・Map など）を、送る前に印を付けて文字にし、受けた側で元に戻す
  transformer: superjson,
  // zod の検証エラーを、項目ごとのメッセージにしてブラウザに返す（型も付く）
  errorFormatter({ shape, error }) {
    return {
      ...shape,
      // tRPC は本番でも例外の message をそのまま返す。DB が断ると Prisma の文（`Invalid prisma.post.create() invocation …`）が
      // ブラウザに届いたので、サーバーの中の失敗は文を差し替える（中身は route.ts の onError でログにだけ出す）
      message: error.code === "INTERNAL_SERVER_ERROR" ? "サーバーでエラーが起きました" : shape.message,
      data: {
        ...shape.data,
        zodError: error.cause instanceof ZodError ? z.flattenError(error.cause) : null,
      },
    };
  },
});

export const createCallerFactory = t.createCallerFactory;
export const createTRPCRouter = t.router;

const timingMiddleware = t.middleware(async ({ next, path }) => {
  const start = Date.now();
  const result = await next();
  console.log(`[TRPC] ${path} took ${Date.now() - start}ms to execute`);
  return result;
});

export const publicProcedure = t.procedure.use(timingMiddleware);
