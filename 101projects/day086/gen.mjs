// node gen.mjs <file> [行数]: day53 の gen.mjs で同じログを NDJSON に書く（7 日に散らす）
import { createWriteStream } from 'node:fs';
import { rng, makeLine } from '../day053/gen.mjs';
const [file, n = '10000000'] = process.argv.slice(2);
const N = Number(n);
const r = rng(53);
const start = Date.UTC(2026, 11, 1); // 2026-12-01 から
const stepMs = (7 * 86_400_000) / N;
const w = createWriteStream(file);
for (let i = 0; i < N; i++) {
  const { ts, ...l } = makeLine(r, i, start, stepMs);
  if (!w.write(`${JSON.stringify({ ts: new Date(Math.floor(ts)).toISOString(), ...l })}\n`)) await new Promise((ok) => w.once('drain', ok));
}
w.end();
