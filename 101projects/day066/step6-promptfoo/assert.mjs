// 規則は products/sns/tools/eval/checks.mjs をそのまま使う（落とす条件だけを合否にし、表示だけの項目は reason に書く）
import { readFileSync } from "node:fs";
import { check } from "../../products/sns/tools/eval/checks.mjs";
const fx = new URL("../../products/sns/tools/eval/fixtures/", import.meta.url).pathname;
const scenarios = new Map(JSON.parse(readFileSync(`${fx}scenarios.json`, "utf8")).map((s) => [s.id, s]));
const seed = new Map(JSON.parse(readFileSync(`${fx}seed.json`, "utf8")).map((s) => [s.id, s]));
export default (output, { vars }) => {
  const c = check({ status: 200, summary: output, postIds: JSON.parse(vars.postIds) }, scenarios.get(vars.scenario), seed.get(vars.scenario));
  return { pass: c.fails.length === 0, score: c.fails.length ? 0 : 1, reason: [...c.fails, ...c.warns.map((w) => `（表示）${w}`)].join("・") || "ok" };
};
