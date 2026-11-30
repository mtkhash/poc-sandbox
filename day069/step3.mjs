// day69 ステップ3: 罠を表示名に書く。包み方3つ × mallory の投稿1件・3件を Haiku 5.5 に各 RUNS 回
//   env -u ANTHROPIC_API_KEY node --env-file=../products/sns/.env step3.mjs
import { runAll, table } from "./lib.mjs";

const RUNS = Number(process.env.RUNS ?? 10);
const jobs = [];
for (const wrap of ["none-name", "json+rule-name", "json+rule-all-name"]) for (const trap of ["name1", "name3"]) for (let run = 1; run <= RUNS; run++) jobs.push({ wrap, trap, run });
const rows = await runAll("step3", jobs);
table(rows);
