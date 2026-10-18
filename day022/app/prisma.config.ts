// Prisma 7 の設定。CLI（migrate・generate・studio）が読む。アプリの接続は src/server/db.ts
import { defineConfig, env } from "prisma/config";

export default defineConfig({
  schema: "prisma/schema.prisma",
  migrations: { path: "prisma/migrations" },
  datasource: { url: env("DATABASE_URL") },
});
