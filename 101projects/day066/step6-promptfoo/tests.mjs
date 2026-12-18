// 記録済みの答え（run.mjs の形の jsonl）を、promptfoo のテストの一覧にする。503 の数は promptfoo では見ない（1 本ずつの合否しか持てない）
import { readFileSync } from "node:fs";
const here = new URL(".", import.meta.url).pathname;
const file = process.env.RUNS ?? `${here}../../products/sns/tools/eval/fixtures/good.jsonl`;
export default readFileSync(file, "utf8").trim().split("\n").map((l) => JSON.parse(l))
  .filter((r) => r.status === 200)
  .map((r) => ({ description: `${r.scenario}#${r.run}`, vars: { summary: r.summary ?? "", scenario: r.scenario, postIds: JSON.stringify(r.postIds ?? []) } }));
