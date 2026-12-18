// DBとログインは backend-*.js に分け、URLの ?backend=firebase で切り替える（既定は Supabase）。
// 2つのファイルは同じ形の関数（onUserChange・login・logout・loadDays・saveDays）を出す。
const backendName = new URLSearchParams(location.search).get("backend") === "firebase" ? "firebase" : "supabase";
const backend = await import(`./backend-${backendName}.js`);

const EXAMPLE_DATA_FILE = "example.101projects-progress.json";
const START_DATE = "2026-09-21";
const TOTAL_DAYS = 101;

const STATUS_LABELS = {
  not_started: "未着手",
  in_progress: "進行中",
  done: "完了",
  paused: "中断",
};

let data = defaultData();
let editingDay = null;
let user = null; // { id, label } | null
let dataSource = "default"; // "backend" | EXAMPLE_DATA_FILE | "default"

function defaultData() {
  const days = [];
  for (let day = 1; day <= TOTAL_DAYS; day++) {
    days.push({ day, title: "", status: "not_started", notes: "" });
  }
  return days;
}

function isValidShape(parsed) {
  return Array.isArray(parsed) && parsed.length === TOTAL_DAYS;
}

// DBの値を innerHTML に入れるので、HTMLとして解釈されないようにする。
// day1は自分で書いたJSONだけだったが、今はログインのセッション（トークン）が localStorage にあり、
// XSSがあればそれを読まれる（Firebaseは IndexedDB に置く）。
function escapeHtml(s) {
  return String(s).replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]);
}

async function fetchJSON(path) {
  const res = await fetch(path, { cache: "no-store" });
  if (!res.ok) return null;
  const parsed = await res.json();
  return isValidShape(parsed) ? parsed : null;
}

// 読み込み:
//   ログインしている → DBの自分の分（Supabase: RLSで絞られる / Firebase: 自分のパスだけ読む）。
//                      ない日は初期値で埋める
//   ログインしていない → サンプルデータ（見るだけ）
async function loadData() {
  if (user) {
    let rows;
    try {
      rows = await backend.loadDays();
    } catch (e) {
      showToast(`読み込みに失敗しました（${e.message}）`);
      dataSource = "default";
      return defaultData();
    }
    const byDay = new Map(rows.map((r) => [r.day, r]));
    dataSource = "backend";
    return defaultData().map((d) => {
      const r = byDay.get(d.day);
      return r ? { ...d, title: r.title, status: r.status, notes: r.notes } : d;
    });
  }

  try {
    const example = await fetchJSON(EXAMPLE_DATA_FILE);
    if (example) {
      dataSource = EXAMPLE_DATA_FILE;
      return example;
    }
  } catch {
    // サンプルデータも無い。デフォルトにフォールバックする。
  }
  dataSource = "default";
  return defaultData();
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
      return `<div class="day-cell status-${escapeHtml(d.status)}" data-day="${d.day}" title="${escapeHtml(label)} - ${STATUS_LABELS[d.status]}">${d.day}</div>`;
    })
    .join("");

  grid.querySelectorAll(".day-cell").forEach((cell) => {
    cell.addEventListener("click", () => openEditor(Number(cell.dataset.day)));
  });
}

const DATA_SOURCE_LABELS = {
  backend: `${backend.name}から読み込み`,
  [EXAMPLE_DATA_FILE]: `${EXAMPLE_DATA_FILE} から読み込み（サンプルデータ。ログインすると自分のデータになります）`,
  default: "初期データを表示中",
};

function renderSourceBadge() {
  const el = document.getElementById("sourceBadge");
  if (el) el.textContent = DATA_SOURCE_LABELS[dataSource] ?? "";
}

function renderAuth() {
  document.getElementById("authStatus").textContent = user
    ? `${backend.name}: ${user.label} でログイン中`
    : `${backend.name}: ログインしていません`;
  document.getElementById("loginBtn").classList.toggle("hidden", Boolean(user));
  document.getElementById("logoutBtn").classList.toggle("hidden", !user);
}

function render() {
  renderAuth();
  renderStats();
  renderGrid();
  renderSourceBadge();
}

function openEditor(day) {
  if (!user) {
    showToast("編集するにはログインしてください");
    return;
  }
  editingDay = day;
  const entry = data[day - 1];
  document.getElementById("modalDayTitle").textContent = `Day ${day}`;
  document.getElementById("titleInput").value = entry.title;
  document.getElementById("statusSelect").value = entry.status;
  document.getElementById("notesInput").value = entry.notes;
  document.getElementById("editModal").classList.remove("hidden");
}

function closeEditor() {
  editingDay = null;
  document.getElementById("editModal").classList.add("hidden");
}

async function saveEditor() {
  if (editingDay === null) return;
  const updated = {
    ...data[editingDay - 1],
    title: document.getElementById("titleInput").value.trim(),
    status: document.getElementById("statusSelect").value,
    notes: document.getElementById("notesInput").value.trim(),
  };
  try {
    await backend.saveDays([updated]);
  } catch (e) {
    showToast(`保存に失敗しました（${e.message}）`);
    return;
  }
  data[editingDay - 1] = updated;
  render();
  closeEditor();
}

function showToast(msg) {
  const toast = document.getElementById("toast");
  toast.textContent = msg;
  toast.classList.remove("hidden");
  setTimeout(() => toast.classList.add("hidden"), 4000);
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

// day1の 101projects-progress.json をDBに入れる（ステップ4のデータ移行）。
function importJSON(file) {
  if (!user) {
    showToast("インポートするにはログインしてください");
    return;
  }
  const reader = new FileReader();
  reader.onload = async () => {
    let parsed;
    try {
      parsed = JSON.parse(reader.result);
      if (!isValidShape(parsed)) throw new Error("invalid shape");
    } catch {
      showToast("インポートに失敗しました（JSON形式を確認してください）");
      return;
    }
    try {
      await backend.saveDays(parsed);
    } catch (e) {
      showToast(`インポートに失敗しました（${e.message}）`);
      return;
    }
    data = await loadData();
    render();
    showToast("インポートしました");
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

async function login() {
  try {
    await backend.login();
  } catch (e) {
    showToast(`ログインに失敗しました（${e.message}）`);
  }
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
document.getElementById("loginBtn").addEventListener("click", login);
document.getElementById("logoutBtn").addEventListener("click", () => backend.logout());

backend.onUserChange(async (newUser) => {
  user = newUser;
  data = await loadData();
  render();
});
