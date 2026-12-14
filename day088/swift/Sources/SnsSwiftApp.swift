import SwiftUI
import OpenAPIURLSession

// day88 ステップ1: 起動時に、v2.yaml から生成したクライアントを作るだけ
@main
struct SnsSwiftApp: App {
    let client = Client(
        serverURL: URL(string: "http://localhost:8101/v2")!,
        transport: URLSessionTransport()
    )

    var body: some Scene {
        WindowGroup {
            NavigationStack {
                List {
                    Text("タイムライン")
                }
                .navigationTitle("SNS（SwiftUI）")
            }
        }
    }
}
