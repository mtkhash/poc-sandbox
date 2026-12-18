import { computeStats, TOTAL_DAYS, type Day } from "../lib/tracker";

export function Stats({ data }: { data: Day[] }) {
  const s = computeStats(data);
  const cards = [
    { label: "完了", value: s.done },
    { label: "進行中", value: s.in_progress },
    { label: "未着手", value: s.not_started },
    { label: "中断", value: s.paused },
    { label: "経過日数", value: `${s.elapsed} / ${TOTAL_DAYS}` },
    { label: "連続達成日数", value: s.streak },
  ];
  return (
    <section className="stats" id="stats">
      {cards.map((c) => (
        <div className="stat-card" key={c.label}>
          <div className="value">{c.value}</div>
          <div className="label">{c.label}</div>
        </div>
      ))}
    </section>
  );
}
