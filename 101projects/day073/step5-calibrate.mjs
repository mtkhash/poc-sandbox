// day73 ステップ5: 手元の Node（V8）で spin(n) の CPU 時間を測り、目標の ms に当たる n を出す
import { readFileSync } from "node:fs";
const src = readFileSync(new URL("./worker/src/index.ts", import.meta.url), "utf8");
const body = /export function spin[\s\S]*?\n}\n/.exec(src)[0].replace("export ", "").replace("(n: number): number", "(n)").replace(/^ *let x = .*$/m, (l) => l);
const spin = new Function(body + "; return spin;")();
for (let i = 0; i < 5; i++) spin(5e6); // 最適化を効かせる
const per = [];
for (let r = 0; r < 5; r++) { const c = process.cpuUsage(); spin(1e8); const u = process.cpuUsage(c); per.push((u.user + u.system) / 1000 / 1e8); }
per.sort(); const ms = per[2];
console.log(`1億回 = ${(ms * 1e8).toFixed(0)}ms（CPU）`);
const out = {};
for (const t of [5, 10, 20, 50, 100, 300, 1000]) out[t] = Math.round(t / ms);
console.log(JSON.stringify(out));
