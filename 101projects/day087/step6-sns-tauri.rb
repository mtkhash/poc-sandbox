# day87 ステップ6: ステップ2の Tauri の .dmg を、手元のファイルから入れる cask（自作の tap）
cask "sns-tauri" do
  version "0.1.0"
  sha256 "16cfc8e95064ae907f2aa94970a9de2de84b3c7e8bd5f9e8ba6700caf1cd7bb9"

  # url と sha256 は、step6.sh が手元の dmg に合わせて書き換える
  url "file:///OUT6/sns-tauri-0.1.0.dmg"
  name "SNS Tauri"
  desc "SNS を開くだけの shell（day87）"
  homepage "http://localhost:8100/"

  app "SNS Tauri.app"

  # ステップ5で分かった、Tauri（WKWebView）が使った後に書く場所
  zap trash: [
    "~/Library/Application Support/dev.mtkhash.day87.tauri",
    "~/Library/Caches/dev.mtkhash.day87.tauri",
    "~/Library/HTTPStorages/dev.mtkhash.day87.tauri",
    "~/Library/HTTPStorages/dev.mtkhash.day87.tauri.binarycookies",
    "~/Library/Preferences/dev.mtkhash.day87.tauri.plist",
    "~/Library/Saved Application State/dev.mtkhash.day87.tauri.savedState",
    "~/Library/WebKit/dev.mtkhash.day87.tauri",
  ]
end
