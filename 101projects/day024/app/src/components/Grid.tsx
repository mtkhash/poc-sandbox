import { memo } from "react";

import { STATUS_LABELS, type Day } from "../lib/tracker";

// day13 の renderGrid は、1マス変わっても101マスの innerHTML を作り直し、101個の addEventListener を貼り直していた。
// React は前の描画との差だけを DOM に反映する（仮想 DOM）。memo は「props が同じなら、この部品の描画を飛ばす」
const DayCell = memo(function DayCell({ entry, onOpen }: { entry: Day; onOpen: (day: number) => void }) {
  const label = entry.title ? `Day ${entry.day}: ${entry.title}` : `Day ${entry.day}`;
  return (
    // {} で入れた文字はエスケープされる（day13 の escapeHtml が要らない）
    <div
      className={`day-cell status-${entry.status}`}
      title={`${label} - ${STATUS_LABELS[entry.status]}`}
      onClick={() => onOpen(entry.day)}
    >
      {entry.day}
    </div>
  );
});

export function Grid({ data, onOpen }: { data: Day[]; onOpen: (day: number) => void }) {
  return (
    <section className="grid" id="grid">
      {data.map((d) => (
        <DayCell key={d.day} entry={d} onOpen={onOpen} />
      ))}
    </section>
  );
}
