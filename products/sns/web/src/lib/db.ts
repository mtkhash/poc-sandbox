import "server-only";
import { Pool } from "pg";

// BFF の DB（bff）。Go の表（sns）には接続できない（002_bff.sql）。
// 開発中の再読み込みで Pool が増えないように globalThis に1つだけ置く
const g = globalThis as unknown as { bffPool?: Pool };
export const pool = (g.bffPool ??= new Pool({
  connectionString: process.env.BFF_DATABASE_URL ?? "postgres://bff:bff@127.0.0.1:5436/bff",
  max: 5,
}));
