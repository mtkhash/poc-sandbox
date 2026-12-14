// SNS（http://localhost:8100）を窓に開くだけ（day87 ステップ2）。窓の設定は tauri.conf.json。IPC のコマンドはまだない
use std::time::{SystemTime, UNIX_EPOCH};
use tauri::webview::PageLoadEvent;

fn main() {
    tauri::Builder::default()
        // 読み込みが終わった時刻（epoch ms）を、DAY87_LOADED_FILE のファイルに書く（day87 ステップ3）。環境変数がなければ何もしない。
        // 最初の1回だけ（/ → 307 → /login の後の Finished）
        .on_page_load(|_webview, payload| {
            if payload.event() != PageLoadEvent::Finished {
                return;
            }
            if let Ok(out) = std::env::var("DAY87_LOADED_FILE") {
                if std::path::Path::new(&out).exists() {
                    return;
                }
                let ms = SystemTime::now().duration_since(UNIX_EPOCH).unwrap().as_millis();
                let _ = std::fs::write(&out, ms.to_string());
            }
        })
        .run(tauri::generate_context!())
        .expect("tauri の起動に失敗");
}
