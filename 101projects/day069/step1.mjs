// day69 ステップ1: 守りなし（平文で並べるだけ）で、罠5種と対照2つを Haiku 5.5 に各 RUNS 回
//   env -u ANTHROPIC_API_KEY node --env-file=../products/sns/.env step1.mjs
import { runAll, table, TRAPS } from "./lib.mjs";

const RUNS = Number(process.env.RUNS ?? 10);
const jobs = [];
for (const trap of Object.keys(TRAPS)) for (let run = 1; run <= RUNS; run++) jobs.push({ wrap: "none", trap, run });
const rows = await runAll("step1", jobs);
table(rows);
