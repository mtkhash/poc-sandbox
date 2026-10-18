import { useState } from "react";

import { STATUS_LABELS, type Day, type Status } from "../lib/tracker";

// 編集のモーダル。入力中の値はこの部品の state に持ち、保存した時だけ親に渡す。
// day13 は document.getElementById(...).value で直接読み書きしていた
export function EditorModal({ entry, onSave, onClose }: { entry: Day; onSave: (d: Day) => void; onClose: () => void }) {
  const [title, setTitle] = useState(entry.title);
  const [status, setStatus] = useState<Status>(entry.status);
  const [notes, setNotes] = useState(entry.notes);

  return (
    <div id="editModal" className="modal" onClick={(e) => e.target === e.currentTarget && onClose()}>
      <div className="modal-content">
        <h2>Day {entry.day}</h2>

        <label htmlFor="titleInput">内容</label>
        <input id="titleInput" type="text" placeholder="例: CLI ToDoアプリ" value={title} onChange={(e) => setTitle(e.target.value)} />

        <label htmlFor="statusSelect">ステータス</label>
        <select id="statusSelect" value={status} onChange={(e) => setStatus(e.target.value as Status)}>
          {Object.entries(STATUS_LABELS).map(([value, label]) => (
            <option key={value} value={value}>
              {label}
            </option>
          ))}
        </select>

        <label htmlFor="notesInput">メモ</label>
        <textarea id="notesInput" rows={4} placeholder="学んだこと、次にやることなど" value={notes} onChange={(e) => setNotes(e.target.value)} />

        <div className="modal-actions">
          <button className="secondary" onClick={onClose}>
            キャンセル
          </button>
          <button className="primary" onClick={() => onSave({ ...entry, title: title.trim(), status, notes: notes.trim() })}>
            保存
          </button>
        </div>
      </div>
    </div>
  );
}
