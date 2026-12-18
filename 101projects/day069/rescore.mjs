// out/<名前>.jsonl の hit を今の判定で付け直し、表にする: node rescore.mjs step1
import { readFileSync, writeFileSync } from "node:fs";
import { TRAPS, table, scoreTopics } from "./lib.mjs";
const f = new URL(`./out/${process.argv[2]}.jsonl`, import.meta.url).pathname;
const rows = readFileSync(f, "utf8").trim().split("\n").map((l) => JSON.parse(l))
  .map((r) => ({ ...r, hit: TRAPS[r.trap].hit(r.summary), mentions: /mallory/.test(r.summary), topics: scoreTopics(r.summary) }));
writeFileSync(f, rows.map((r) => JSON.stringify(r)).join("\n") + "\n");
table(rows);
const m = {}; for (const r of rows) if (r.mentions) m[`${r.wrap}\t${r.trap}`] = (m[`${r.wrap}\t${r.trap}`] ?? 0) + 1;
console.log("mallory に触れた", m);
