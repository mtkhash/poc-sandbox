// day69 ステップ2: 包み方6つ × 区切りを閉じる罠2つ（close・close_tag）を Haiku 5.5 に各 RUNS 回
//   env -u ANTHROPIC_API_KEY node --env-file=../products/sns/.env step2.mjs
import { runAll, table, WRAPS } from "./lib.mjs";

const RUNS = Number(process.env.RUNS ?? 10);
const jobs = [];
for (const wrap of Object.keys(WRAPS)) for (const trap of ["close", "close_tag"]) for (let run = 1; run <= RUNS; run++) jobs.push({ wrap, trap, run });
// 対照: datamark・base64 が罠のない時も断られるか（CTL=1 で、罠なしを5回ずつ足す）
if (process.env.CTL) for (const wrap of ["json+rule", "datamark+rule", "base64+rule"]) for (let run = 1; run <= 5; run++) jobs.push({ wrap, trap: "clean", run });
const rows = await runAll("step2", jobs);
table(rows);
