// トラッカーのデータの形と計算（画面に依存しない部分）。day13 の app.js の前半をそのまま TypeScript にした

export const START_DATE = "2026-09-21";
export const TOTAL_DAYS = 101;

export const STATUS_LABELS = {
  not_started: "未着手",
  in_progress: "進行中",
  done: "完了",
  paused: "中断",
} as const;

export type Status = keyof typeof STATUS_LABELS;

export type Day = {
  day: number;
  title: string;
  status: Status;
  notes: string;
};

export function defaultData(): Day[] {
  return Array.from({ length: TOTAL_DAYS }, (_, i) => ({ day: i + 1, title: "", status: "not_started", notes: "" }));
}

export function isValidShape(parsed: unknown): parsed is Day[] {
  return Array.isArray(parsed) && parsed.length === TOTAL_DAYS;
}

// DB にない日は初期値で埋める（保存した日だけが DB に入る。day13 と同じ）
export function mergeRows(rows: Day[]): Day[] {
  const byDay = new Map(rows.map((r) => [r.day, r]));
  return defaultData().map((d) => {
    const r = byDay.get(d.day);
    return r ? { ...d, title: r.title, status: r.status, notes: r.notes } : d;
  });
}

export function computeStats(data: Day[], today = new Date()) {
  const counts = { not_started: 0, in_progress: 0, done: 0, paused: 0 };
  for (const d of data) counts[d.status]++;

  let streak = 0;
  for (const d of data) {
    if (d.status === "done") streak++;
    else break;
  }

  const start = new Date(START_DATE + "T00:00:00");
  const elapsed = Math.max(0, Math.min(TOTAL_DAYS, Math.floor((today.getTime() - start.getTime()) / 86400000) + 1));
  return { ...counts, streak, elapsed };
}

export function toMarkdown(data: Day[]): string {
  const header = "| Day | 内容 | ステータス |\n|-----|------|-----------|";
  const rows = data
    .filter((d) => d.status !== "not_started")
    .map((d) => `| day${d.day} | ${d.title || "(未定)"} | ${STATUS_LABELS[d.status]} |`);
  return [header, ...rows].join("\n");
}
