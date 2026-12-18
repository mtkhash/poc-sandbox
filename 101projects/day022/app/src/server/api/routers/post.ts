import bcrypt from "bcryptjs";
import { desc, lt } from "drizzle-orm";
import { z } from "zod";

import { createPostInput, deletePostInput } from "~/lib/postInput";
import { createTRPCRouter, publicProcedure } from "~/server/api/trpc";
import { ddb } from "~/server/drizzle/db";
import { posts } from "~/server/drizzle/schema";

// PHP の password_hash・Laravel・day21 の pgcrypto と同じコスト。ハッシュにするのは DB でなく Node（アプリ）の中
const BCRYPT_COST = 10;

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

  // list と同じ結果を Drizzle で（ステップ5で比べる用）。SQL の形をそのまま TS で書く
  listDrizzle: publicProcedure
    .input(z.object({ before: z.number().int().positive().optional() }))
    .query(async ({ input }) => {
      const rows = await ddb
        // 列を書いた分だけが戻り値の型になる（Prisma の omit に当たる。書かなければ deleteKeyHash も読む）
        .select({ id: posts.id, name: posts.name, body: posts.body, createdAt: posts.createdAt })
        .from(posts)
        .where(input.before ? lt(posts.id, input.before) : undefined)
        .orderBy(desc(posts.id))
        .limit(PAGE_SIZE + 1);
      const list = rows.slice(0, PAGE_SIZE);
      return {
        posts: list,
        next: rows.length > PAGE_SIZE ? list.at(-1)!.id : null,
        generatedAt: new Date(),
      };
    }),

  // 書き込みは mutation（HTTP では POST だけ。query は GET でも呼べる）
  create: publicProcedure.input(createPostInput).mutation(async ({ ctx, input }) => {
    const deleteKeyHash = input.deleteKey ? await bcrypt.hash(input.deleteKey, BCRYPT_COST) : "";
    const post = await ctx.db.post.create({
      data: { name: input.name, body: input.body, deleteKeyHash },
      select: { id: true },
    });
    return post;
  }),

  // 消せたら ok: true。「投稿がない」と「削除キーが違う」は言い分けない（day17 と同じ）
  delete: publicProcedure.input(deletePostInput).mutation(async ({ ctx, input }) => {
    // 照合の時だけハッシュを読む（db.ts の omit を外す）
    const post = await ctx.db.post.findUnique({
      where: { id: input.id },
      omit: { deleteKeyHash: false },
    });
    if (!post?.deleteKeyHash || !(await bcrypt.compare(input.deleteKey, post.deleteKeyHash))) {
      return { ok: false };
    }
    // 読んでから消すまでの間に、別のリクエストが消していても例外にしない（delete は0件だと例外）
    const { count } = await ctx.db.post.deleteMany({
      where: { id: post.id, deleteKeyHash: post.deleteKeyHash },
    });
    return { ok: count === 1 };
  }),
});
