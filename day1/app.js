const STORAGE_KEY = "101projects-progress-v1";
const START_DATE = "2026-09-21";
const TOTAL_DAYS = 101;

const STATUS_LABELS = {
  not_started: "未着手",
  in_progress: "進行中",
  done: "完了",
  paused: "中断",
};

let data = loadData();
let editingDay = null;

function dateForDay(day) {
  const start = new Date(START_DATE + "T00:00:00");
  start.setDate(start.getDate() + (day - 1));
  return start.toISOString().slice(0, 10);
}

function defaultData() {
  const days = [];
  for (let day = 1; day <= TOTAL_DAYS; day++) {
    days.push({
      day,
      date: dateForDay(day),
      title: day === 1 ? "101projects 進捗トラッカー" : "",
      status: day === 1 ? "in_progress" : "not_started",
      notes: "",
    });
  }
  return days;
}

function loadData() {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (!raw) return defaultData();
    const parsed = JSON.parse(raw);
    if (!Array.isArray(parsed) || parsed.length !== TOTAL_DAYS) return defaultData();
    return parsed;
  } catch {
    return defaultData();
  }
}

function saveData() {
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(data));
  } catch {
    showToast("保存に失敗しました（ブラウザのストレージ設定を確認してください）");
  }
}

function computeStats() {
  const counts = { not_started: 0, in_progress: 0, done: 0, paused: 0 };
  for (const d of data) counts[d.status]++;

  let streak = 0;
  for (const d of data) {
    if (d.status === "done") streak++;
    else break;
  }

  const today = new Date();
  const start = new Date(START_DATE + "T00:00:00");
  const elapsed = Math.max(0, Math.min(TOTAL_DAYS, Math.floor((today - start) / 86400000) + 1));

  return { ...counts, streak, elapsed };
}

function renderStats() {
  const s = computeStats();
  const cards = [
    { label: "完了", value: s.done },
    { label: "進行中", value: s.in_progress },
    { label: "未着手", value: s.not_started },
    { label: "中断", value: s.paused },
    { label: "経過日数", value: `${s.elapsed} / ${TOTAL_DAYS}` },
    { label: "連続達成日数", value: s.streak },
  ];
  document.getElementById("stats").innerHTML = cards
    .map(
      (c) => `<div class="stat-card"><div class="value">${c.value}</div><div class="label">${c.label}</div></div>`
    )
    .join("");
}

function renderGrid() {
  const grid = document.getElementById("grid");
  grid.innerHTML = data
    .map((d) => {
      const label = d.title ? `Day ${d.day}: ${d.title}` : `Day ${d.day}`;
      return `<div class="day-cell status-${d.status}" data-day="${d.day}" title="${label} (${d.date}) - ${STATUS_LABELS[d.status]}">${d.day}</div>`;
    })
    .join("");

  grid.querySelectorAll(".day-cell").forEach((cell) => {
    cell.addEventListener("click", () => openEditor(Number(cell.dataset.day)));
  });
}

function render() {
  renderStats();
  renderGrid();
}

function openEditor(day) {
  editingDay = day;
  const entry = data[day - 1];
  document.getElementById("modalDayTitle").textContent = `Day ${day}`;
  document.getElementById("modalDate").textContent = entry.date;
  document.getElementById("titleInput").value = entry.title;
  document.getElementById("statusSelect").value = entry.status;
  document.getElementById("notesInput").value = entry.notes;
  document.getElementById("editModal").classList.remove("hidden");
}

function closeEditor() {
  editingDay = null;
  document.getElementById("editModal").classList.add("hidden");
}

function saveEditor() {
  if (editingDay === null) return;
  const entry = data[editingDay - 1];
  entry.title = document.getElementById("titleInput").value.trim();
  entry.status = document.getElementById("statusSelect").value;
  entry.notes = document.getElementById("notesInput").value.trim();
  saveData();
  render();
  closeEditor();
}

function showToast(msg) {
  const toast = document.getElementById("toast");
  toast.textContent = msg;
  toast.classList.remove("hidden");
  setTimeout(() => toast.classList.add("hidden"), 2500);
}

function exportJSON() {
  const blob = new Blob([JSON.stringify(data, null, 2)], { type: "application/json" });
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = "101projects-progress.json";
  a.click();
  URL.revokeObjectURL(url);
}

function importJSON(file) {
  const reader = new FileReader();
  reader.onload = () => {
    try {
      const parsed = JSON.parse(reader.result);
      if (!Array.isArray(parsed) || parsed.length !== TOTAL_DAYS) {
        throw new Error("invalid shape");
      }
      data = parsed;
      saveData();
      render();
      showToast("インポートしました");
    } catch {
      showToast("インポートに失敗しました（JSON形式を確認してください）");
    }
  };
  reader.readAsText(file);
}

function exportMarkdown() {
  const header = "| Day | 内容 | ステータス |\n|-----|------|-----------|";
  const rows = data
    .filter((d) => d.status !== "not_started")
    .map((d) => `| day${d.day} | ${d.title || "(未定)"} | ${STATUS_LABELS[d.status]} |`);
  const md = [header, ...rows].join("\n");

  navigator.clipboard
    .writeText(md)
    .then(() => showToast("Markdownをクリップボードにコピーしました"))
    .catch(() => showToast("コピーに失敗しました"));
}

document.getElementById("saveBtn").addEventListener("click", saveEditor);
document.getElementById("cancelBtn").addEventListener("click", closeEditor);
document.getElementById("editModal").addEventListener("click", (e) => {
  if (e.target.id === "editModal") closeEditor();
});
document.getElementById("exportJsonBtn").addEventListener("click", exportJSON);
document.getElementById("exportMdBtn").addEventListener("click", exportMarkdown);
document.getElementById("importJsonInput").addEventListener("change", (e) => {
  const file = e.target.files[0];
  if (file) importJSON(file);
  e.target.value = "";
});

render();
