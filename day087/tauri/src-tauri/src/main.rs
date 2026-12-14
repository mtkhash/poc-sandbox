// SNS（http://localhost:8100）を窓に開くだけ（day87 ステップ2）。窓の設定は tauri.conf.json。IPC のコマンドはまだない
fn main() {
    tauri::Builder::default()
        .run(tauri::generate_context!())
        .expect("tauri の起動に失敗");
}
