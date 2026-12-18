// 投稿・削除の入力のルール。サーバーの手続き（.input）とブラウザのフォーム（送る前の確認）で同じものを使う
import { z } from "zod";

// zod 4 の文字列の .max() は文字の数（コードポイント）で数える。DB の VARCHAR(30)・char_length と同じ（絵文字も1）。
// 前後の空白を取った後の値で数えるため、transform の後に pipe でつなぐ
const text = (max: number) =>
  z
    .string()
    .refine((v) => v.isWellFormed(), "文字コードが正しくありません") // 対になっていないサロゲート（JSON の "\ud800"）
    .transform((v) => v.replace(/\r\n/g, "\n").trim()) // CRLF を LF に（day17 と同じ）
    .pipe(z.string().max(max, `${max}文字以内にしてください`));

export const createPostInput = z.object({
  name: text(30).transform((v) => v || "名無しさん"),
  body: text(500).refine((v) => v.length > 0, "本文を入れてください"),
  deleteKey: text(16), // 空なら消せない投稿
});

export const deletePostInput = z.object({
  id: z.number().int().positive().max(2147483647), // PostgreSQL の integer の上限
  deleteKey: z.string().max(100),
});
