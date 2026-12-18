// Drizzle のスキーマ（TS で書く。生成しない）。表は Prisma のマイグレーションで作ったものを、Drizzle からは読むだけに使う。
// drizzle-kit pull で DB から作った物を元にした。pull は CHECK 制約まで取り込んだが、
// 空の文字列の既定値を .default(') と壊れた TS で書き出し、日時を mode: 'string'（文字列で返す）にしたので直した
import { sql } from "drizzle-orm";
import { check, pgTable, serial, text, timestamp, varchar } from "drizzle-orm/pg-core";

export const posts = pgTable(
  "posts",
  {
    id: serial().primaryKey(),
    name: varchar({ length: 30 }).notNull(),
    body: varchar({ length: 500 }).notNull(),
    deleteKeyHash: text("delete_key_hash").default("").notNull(),
    createdAt: timestamp("created_at", { withTimezone: true, mode: "date" }).defaultNow().notNull(),
  },
  (t) => [
    check("posts_name_check", sql`char_length(${t.name}) between 1 and 30`),
    check("posts_body_check", sql`char_length(${t.body}) between 1 and 500`),
  ],
);
