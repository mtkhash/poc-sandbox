// drizzle-kit（pull・generate・migrate）の設定。このアプリでは、表は Prisma のマイグレーションで作り、Drizzle は読むだけに使う
import { defineConfig } from "drizzle-kit";

export default defineConfig({
  dialect: "postgresql",
  schema: "./src/server/drizzle/schema.ts",
  out: "./drizzle", // pull が書き出す先（比べるために見るだけ。git には入れない）
  dbCredentials: { url: process.env.DATABASE_URL! },
  tablesFilter: ["posts"], // Prisma の _prisma_migrations は読まない
});
