import { z } from "zod";

import { createTRPCRouter, publicProcedure } from "~/server/api/trpc";

export const PAGE_SIZE = 20;

// tRPC の「手続き」。ブラウザからは /api/trpc/post.list の HTTP で、Server Component からは関数として直接呼ばれる。
// 引数は zod で確かめ、その型（{ before?: number }）がそのまま呼ぶ側の型になる（day14 の OpenAPI から生成した型に当たるものを、書かずに得る）
export const postRouter = createTRPCRouter({
  // before を渡すと「その id より古い」20件（day21 と同じキーセットページング）
  list: publicProcedure
    .input(z.object({ before: z.number().int().positive().optional() }))
    .query(async ({ ctx, input }) => {
      const rows = await ctx.db.post.findMany({
        where: input.before ? { id: { lt: input.before } } : undefined,
        orderBy: { id: "desc" },
        take: PAGE_SIZE + 1, // 1件多く読み、次のページがあるかを知る
      });
      const posts = rows.slice(0, PAGE_SIZE);
      return {
        posts,
        next: rows.length > PAGE_SIZE ? posts.at(-1)!.id : null,
        generatedAt: new Date(),
      };
    }),
});
