// day88 ステップ3（実験用）: 起動・投稿の時刻を、Mac で待つ小さな受け口（step3-collect.py、localhost:9988）に送る。受け口がなければ黙って捨てる。
// 時刻は壁時計の ms（シミュレーターは Mac と同じ時計）。プロセスの開始の時刻は JS からは取れないので、Mac 側で simctl launch の直前の時刻と比べる
export function mark(ev: string, extra: Record<string, unknown> = {}) {
  const body = JSON.stringify({ app: 'rn', ev, t: Date.now(), ...extra });
  fetch('http://localhost:9988/ev', { method: 'POST', body }).catch(() => {});
}

// Hermes の JS の heap（取れる時だけ）
export function hermesHeap(): Record<string, number> {
  const h = (globalThis as any).HermesInternal;
  const s = h?.getInstrumentedStats?.();
  return s ? { js_heapSize: s.js_heapSize, js_allocatedBytes: s.js_allocatedBytes, js_numGCs: s.js_numGCs } : {};
}
