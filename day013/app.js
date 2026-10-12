// supabase-js はビルドなしで使うため、CDNのESMを版を固定して読む。
import { createClient } from "https://cdn.jsdelivr.net/npm/@supabase/supabase-js@2.117.3/+esm";
import { SUPABASE_URL, SUPABASE_PUBLISHABLE_KEY } from "./config.js";

const EXAMPLE_DATA_FILE = "example.101projects-progress.json";
const START_DATE = "2026-09-21";
const TOTAL_DAYS = 101;

const STATUS_LABELS = {
  not_started: "未着手",
  in_progress: "進行中",
  done: "完了",
  paused: "中断",
};

// flowType: "pkce" で、ログイン後のリダイレクトにトークンではなく一度きりのコード（?code=）を載せる。
// 既定の implicit だと、アクセストークンがURLのフラグメント（#access_token=）に載って戻ってくる。
const supabase = createClient(SUPABASE_URL, SUPABASE_PUBLISHABLE_KEY, {
  auth: { flowType: "pkce" },
});

let data = defaultData();
let editingDay = null;
let session = null;
let dataSource = "default"; // "supabase" | EXAMPLE_DATA_FILE | "default"

function dateForDay(day) {
  const start = new Date(START_DATE + "T00:00:00");
  start.setDate(start.getDate() + (day - 1));
  return start.toISOString().slice(0, 10);
}

function defaultData() {
  const days = [];
  for (let day = 1; day <= TOTAL_DAYS; day++) {
    days.push({ day, date: dateForDay(day), title: "", status: "not_started", notes: "" });
  }
  return days;
}

function isValidShape(parsed) {
  return Array.isArray(parsed) && parsed.length === TOTAL_DAYS;
}

// DBの値を innerHTML に入れるので、HTMLとして解釈されないようにする。
// day1は自分で書いたJSONだけだったが、今はログインのセッション（トークン）が localStorage にあり、
// XSSがあればそれを読まれる。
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
//   ログインしている → Supabaseの days（自分の行だけ。RLSで絞られる）。行がない日は初期値で埋める
//   ログインしていない → サンプルデータ（見るだけ）
async function loadData() {
  if (session) {
    const { data: rows, error } = await supabase
      .from("days")
      .select("day, title, status, notes, updated_at")
      .order("day");
    if (error) {
      showToast(`読み込みに失敗しました（${error.message}）`);
      dataSource = "default";
      return defaultData();
    }
    const byDay = new Map(rows.map((r) => [r.day, r]));
    dataSource = "supabase";
    return defaultData().map((d) => ({ ...d, ...byDay.get(d.day) }));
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

// 1日分〜複数日分を書く。user_id は送らず、DBの既定値（auth.uid()）に任せる。
// (user_id, day) が既にあれば更新（upsert）なので、INSERT と UPDATE の両方のポリシーが要る。
async function saveDays(entries) {
  const rows = entries.map(({ day, title, status, notes }) => ({ day, title, status, notes }));
  const { error } = await supabase.from("days").upsert(rows, { onConflict: "user_id,day" });
  return error;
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
      return `<div class="day-cell status-${escapeHtml(d.status)}" data-day="${d.day}" title="${escapeHtml(label)} (${d.date}) - ${STATUS_LABELS[d.status]}">${d.day}</div>`;
    })
    .join("");

  grid.querySelectorAll(".day-cell").forEach((cell) => {
    cell.addEventListener("click", () => openEditor(Number(cell.dataset.day)));
  });
}

const DATA_SOURCE_LABELS = {
  supabase: "Supabaseから読み込み",
  [EXAMPLE_DATA_FILE]: `${EXAMPLE_DATA_FILE} から読み込み（サンプルデータ。ログインすると自分のデータになります）`,
  default: "初期データを表示中",
};

function renderSourceBadge() {
  const el = document.getElementById("sourceBadge");
  if (el) el.textContent = DATA_SOURCE_LABELS[dataSource] ?? "";
}

function renderAuth() {
  const user = session?.user;
  document.getElementById("authStatus").textContent = user
    ? `${user.user_metadata?.user_name ?? user.email ?? user.id} でログイン中`
    : "ログインしていません";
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
  if (!session) {
    showToast("編集するにはログインしてください");
    return;
  }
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

async function saveEditor() {
  if (editingDay === null) return;
  const updated = {
    ...data[editingDay - 1],
    title: document.getElementById("titleInput").value.trim(),
    status: document.getElementById("statusSelect").value,
    notes: document.getElementById("notesInput").value.trim(),
  };
  const error = await saveDays([updated]);
  if (error) {
    showToast(`保存に失敗しました（${error.message}）`);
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
  if (!session) {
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
    const error = await saveDays(parsed);
    if (error) {
      showToast(`インポートに失敗しました（${error.message}）`);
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
  const { error } = await supabase.auth.signInWithOAuth({
    provider: "github",
    // 戻る先。SupabaseのURL Configuration（Site URL / Redirect URLs）に入っていないと、Site URLに戻される。
    options: { redirectTo: location.origin + location.pathname },
  });
  if (error) showToast(`ログインに失敗しました（${error.message}）`);
}

async function logout() {
  await supabase.auth.signOut();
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
document.getElementById("logoutBtn").addEventListener("click", logout);

// ログイン・ログアウト・トークンの更新のたびに呼ばれる。最初の1回（INITIAL_SESSION）で、
// PKCEの ?code= をセッションに交換した結果も届く。
// コールバックの中で supabase の他の関数を await すると詰まることがあるので、setTimeout で外に出す。
supabase.auth.onAuthStateChange((event, newSession) => {
  const changedUser = session?.user?.id !== newSession?.user?.id;
  session = newSession;
  if (event === "INITIAL_SESSION" || changedUser) {
    setTimeout(async () => {
      data = await loadData();
      render();
    }, 0);
  }
});
