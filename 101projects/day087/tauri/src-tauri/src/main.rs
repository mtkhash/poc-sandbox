// SNS（http://localhost:8100）をウィンドウに開く shell（day87 ステップ2）。ウィンドウの設定は tauri.conf.json
use std::sync::atomic::{AtomicBool, Ordering};
use std::time::{SystemTime, UNIX_EPOCH};
use tauri::webview::PageLoadEvent;
use tauri::Manager;

fn now_ms() -> u128 {
    SystemTime::now().duration_since(UNIX_EPOCH).unwrap().as_millis()
}

// メモを app_data_dir/notes/ に1ファイル書き、パスを返す（day87 ステップ4）。
// 画面からは invoke("save_note", { text }) で呼ぶ。呼べるかどうかは capabilities（許可表）が決める
#[tauri::command]
fn save_note(app: tauri::AppHandle, text: String) -> Result<String, String> {
    let dir = app.path().app_data_dir().map_err(|e| e.to_string())?.join("notes");
    std::fs::create_dir_all(&dir).map_err(|e| e.to_string())?;
    let p = dir.join(format!("{}.txt", now_ms()));
    std::fs::write(&p, text).map_err(|e| e.to_string())?;
    Ok(p.display().to_string())
}

// 実験用の口（day87 ステップ4）。DAY87_LAB があれば、最初のページ（/ か /login）の読み込みが終わった時に Rust からページに JS を流す
//   ipc   : invoke("save_note") を呼ぶ。DOM に差し込んだ <script>（XSS の代わり）からも呼ばせる
//   login : DAY87_NAME・DAY87_PASS でフォームを埋めて送る
//   other : 127.0.0.1:8100 に移ってから ipc と同じ JS を流す
// 流した JS は、結果を /__day87?r=<JSON> へ移って渡す。それを on_page_load で受け、DAY87_RESULT のファイルに書く
static LAB_STARTED: AtomicBool = AtomicBool::new(false);

const IPC_JS: &str = r#"(async () => {
  const r = { tauri: typeof window.__TAURI__, internals: typeof window.__TAURI_INTERNALS__, origin: location.origin };
  try { r.invoke = await window.__TAURI_INTERNALS__.invoke("save_note", { text: "day87 from eval" }); }
  catch (e) { r.error = String(e); }
  window.__d87 = "not-run";
  const s = document.createElement("script");
  s.textContent = "window.__d87 = 'ran'; try { window.__TAURI_INTERNALS__.invoke('save_note', { text: 'day87 from injected script' }).then((p) => { window.__d87 = 'ran-saved:' + p; }).catch((e) => { window.__d87 = 'ran-error:' + e; }); } catch (e) { window.__d87 = 'ran-throw:' + e; }";
  document.body.appendChild(s);
  await new Promise((ok) => setTimeout(ok, 1000));
  r.injected = window.__d87;
  location.href = "/__day87?r=" + encodeURIComponent(JSON.stringify(r));
})();"#;

fn login_js(name: &str, pass: &str) -> String {
    format!(
        r#"(async () => {{
  const set = (sel, v) => {{ const el = document.querySelector(sel); el.value = v; el.dispatchEvent(new Event("input", {{ bubbles: true }})); }};
  set('input[name="name"]', {name});
  set('input[name="password"]', {pass});
  const btn = [...document.querySelectorAll("form button")].find((b) => b.textContent.includes("ログイン"));
  btn.click();
  await new Promise((ok) => setTimeout(ok, 5000));
  const r = {{ url: location.pathname, h1: document.querySelector("h1")?.textContent ?? null,
    alerts: [...document.querySelectorAll('[role="alert"]')].map((a) => a.textContent).filter(Boolean),
    documentCookie: document.cookie }};
  location.href = "/__day87?r=" + encodeURIComponent(JSON.stringify(r));
}})();"#,
        name = serde_json::to_string(name).unwrap(),
        pass = serde_json::to_string(pass).unwrap()
    )
}

fn append(line: &str) {
    if let Ok(out) = std::env::var("DAY87_RESULT") {
        use std::io::Write;
        if let Ok(mut f) = std::fs::OpenOptions::new().create(true).append(true).open(out) {
            let _ = writeln!(f, "{line}");
        }
    }
}

// 自動更新を試す口（day87 ステップ5）。DAY87_UPDATE_LOG がある時だけ updater の plugin を入れ、起動した時に1回確かめて入れる。
// 更新の場所・公開鍵は tauri.conf.json の plugins.updater（step5.sh が --config で渡す）。出来事を DAY87_UPDATE_LOG に1行ずつ書く
fn update_log(line: &str) {
    if let Ok(out) = std::env::var("DAY87_UPDATE_LOG") {
        use std::io::Write;
        if let Ok(mut f) = std::fs::OpenOptions::new().create(true).append(true).open(out) {
            let _ = writeln!(f, "{} {line}", now_ms());
        }
    }
}

fn check_update(app: tauri::AppHandle) {
    use tauri_plugin_updater::UpdaterExt;
    tauri::async_runtime::spawn(async move {
        update_log(&format!("current {}", app.package_info().version));
        let updater = match app.updater() {
            Ok(u) => u,
            Err(e) => return update_log(&format!("updater error {e}")),
        };
        match updater.check().await {
            Ok(Some(up)) => {
                update_log(&format!("available {}", up.version));
                match up.download_and_install(|_, _| {}, || {}).await {
                    Ok(()) => update_log("installed"),
                    Err(e) => update_log(&format!("install error {e}")),
                }
            }
            Ok(None) => update_log("no update"),
            Err(e) => update_log(&format!("check error {e}")),
        }
    });
}

fn main() {
    let mut builder = tauri::Builder::default();
    if std::env::var("DAY87_UPDATE_LOG").is_ok() {
        builder = builder.plugin(tauri_plugin_updater::Builder::new().build()).setup(|app| {
            check_update(app.handle().clone());
            Ok(())
        });
    }
    builder
        .invoke_handler(tauri::generate_handler![save_note])
        .on_page_load(|webview, payload| {
            if payload.event() != PageLoadEvent::Finished {
                return;
            }
            // 読み込みが終わった時刻（epoch ms）を、DAY87_LOADED_FILE のファイルに書く（day87 ステップ3）。最初の1回だけ
            if let Ok(out) = std::env::var("DAY87_LOADED_FILE") {
                if !std::path::Path::new(&out).exists() {
                    let _ = std::fs::write(&out, now_ms().to_string());
                }
            }
            // 実験用の口（day87 ステップ4）
            let Ok(lab) = std::env::var("DAY87_LAB") else { return };
            let url = payload.url().clone();
            append(&format!("load {url}"));
            if url.path() == "/__day87" {
                let r = url.query_pairs().find(|(k, _)| k == "r").map(|(_, v)| v.into_owned()).unwrap_or_default();
                append(&format!("result {r}"));
                // Cookie は WebKit の店から読む。読み込みの知らせの中（メインスレッド）で待つと止まるので、別のスレッドで
                let wv = webview.clone();
                std::thread::spawn(move || {
                    let line = match wv.cookies_for_url("http://localhost:8100/".parse().unwrap()) {
                        Ok(cs) => format!("cookies {:?}", cs.iter().map(|c| format!("{}(secure={:?},httpOnly={:?})", c.name(), c.secure(), c.http_only())).collect::<Vec<_>>()),
                        Err(e) => format!("cookies error {e}"),
                    };
                    append(&line);
                    append("done");
                });
                return;
            }
            // other : 別のオリジン（127.0.0.1 は localhost と別）に移ってから、ipc と同じ JS を流す
            // ログインが残っていると / がそのまま開く（/login へ移らない）。/ と /login のどちらでも始める
            let entry = url.path() == "/" || url.path() == "/login";
            if lab == "other" && entry {
                if url.host_str() == Some("localhost") {
                    let _ = webview.eval("location.href = 'http://127.0.0.1:8100/login';");
                    return;
                }
                if !LAB_STARTED.swap(true, Ordering::SeqCst) {
                    append(&format!("start {lab} origin={}", url.origin().ascii_serialization()));
                    let _ = webview.eval(IPC_JS);
                }
                return;
            }
            if entry && !LAB_STARTED.swap(true, Ordering::SeqCst) {
                append(&format!("start {lab} origin={}", url.origin().ascii_serialization()));
                let js = if lab == "login" {
                    login_js(&std::env::var("DAY87_NAME").unwrap_or_default(), &std::env::var("DAY87_PASS").unwrap_or_default())
                } else {
                    IPC_JS.to_string()
                };
                let _ = webview.eval(&js);
            }
        })
        .run(tauri::generate_context!())
        .expect("tauri の起動に失敗");
}
