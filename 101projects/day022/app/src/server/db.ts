import "server-only";
import { PrismaPg } from "@prisma/adapter-pg";

import { env } from "~/env";
import { PrismaClient } from "~/generated/prisma/client";

// Prisma 7 は DB への接続を「ドライバーアダプター」（ここでは node-postgres）に任せる
const createPrismaClient = () =>
  new PrismaClient({
    adapter: new PrismaPg({ connectionString: env.DATABASE_URL }),
    log: env.NODE_ENV === "development" ? ["query", "error", "warn"] : ["error"],
    // 削除キーのハッシュは、既定で読まない（day21 の「列を指定した GRANT」に当たることを、型と SELECT の両方で行う）。
    // 照合の時だけ omit: { deleteKeyHash: false } で読む
    omit: { post: { deleteKeyHash: true } },
  });

// next dev はファイルを保存するたびにモジュールを読み直すので、接続のプールが増えないよう globalThis に1つだけ置く
const globalForPrisma = globalThis as unknown as {
  prisma: ReturnType<typeof createPrismaClient> | undefined;
};

export const db = globalForPrisma.prisma ?? createPrismaClient();

if (env.NODE_ENV !== "production") globalForPrisma.prisma = db;
