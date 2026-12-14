import AuthenticationServices
import HTTPTypes
import OpenAPIRuntime
import OpenAPIURLSession
import SwiftUI

// day88 ステップ2: システムのブラウザ（ASWebAuthenticationSession）でログインし、Keychain のトークンで /v2/me を呼ぶ
@main
struct SnsSwiftApp: App {
    var body: some Scene {
        WindowGroup { ContentView() }
    }
}

// 生成したクライアントに Bearer を付ける
struct BearerMiddleware: ClientMiddleware {
    let token: String
    func intercept(_ request: HTTPRequest, body: HTTPBody?, baseURL: URL, operationID: String,
                   next: @Sendable (HTTPRequest, HTTPBody?, URL) async throws -> (HTTPResponse, HTTPBody?)) async throws -> (HTTPResponse, HTTPBody?) {
        var r = request
        r.headerFields[.authorization] = "Bearer \(token)"
        return try await next(r, body, baseURL)
    }
}

// Go の time.Time は RFC3339Nano（2026-12-14T14:50:02.096429Z）で、小数は 0 の時に消える。
// 生成したクライアントの既定（.iso8601）は小数を受けずにデコードで落ちるので、両方を受ける（day88 ステップ2）。
// TS の生成した型は date-time をただの string にするので、この食い違いに気づかない
struct FlexibleISO8601: DateTranscoder {
    func encode(_ date: Date) throws -> String { date.ISO8601Format(.iso8601.time(includingFractionalSeconds: true)) }
    func decode(_ s: String) throws -> Date {
        if let d = try? Date(s, strategy: .iso8601.time(includingFractionalSeconds: true)) { return d }
        if let d = try? Date(s, strategy: .iso8601) { return d }
        throw DecodingError.dataCorrupted(.init(codingPath: [], debugDescription: "ISO8601 ではありません: \(s)"))
    }
}

struct ContentView: View {
    @Environment(\.webAuthenticationSession) private var webAuth
    @State private var name: String?
    @State private var message = ""
    @State private var busy = false

    var body: some View {
        NavigationStack {
            List {
                if let name {
                    Text("ログイン中: \(name)").accessibilityIdentifier("me-name")
                    Button("ログアウト") {
                        Keychain.remove("access"); Keychain.remove("refresh"); self.name = nil
                    }
                } else {
                    Button("SNS でログイン") { Task { await login() } }
                        .accessibilityIdentifier("login")
                        .disabled(busy)
                }
                if !message.isEmpty { Text(message).foregroundStyle(.red).accessibilityIdentifier("error") }
            }
            .navigationTitle("SNS（SwiftUI）")
            .task { await loadMe() }
        }
    }

    func login() async {
        busy = true
        defer { busy = false }
        do {
            let clientID = try await OAuth.clientID()
            let verifier = PKCE.verifier(), state = PKCE.verifier()
            let url = OAuth.authorizeURL(clientID: clientID, challenge: PKCE.challenge(verifier), state: state)
            // .shared: Safari と Cookie を共有する（prefersEphemeralWebBrowserSession = false）
            let ephemeral = ProcessInfo.processInfo.environment["SNS_EPHEMERAL"] == "1" || UserDefaults.standard.bool(forKey: "sns.ephemeral")
            let cb = try await webAuth.authenticate(using: url, callbackURLScheme: SNS.scheme,
                                                    preferredBrowserSession: ephemeral ? .ephemeral : .shared)
            let code = try OAuth.code(from: cb, state: state)
            let t = try await OAuth.token(["grant_type": "authorization_code", "code": code, "code_verifier": verifier,
                                           "redirect_uri": SNS.redirect, "client_id": clientID, "resource": SNS.resource])
            let st = Keychain.set(t.access_token, for: "access")
            if st != errSecSuccess { message = "Keychain に入れられません: \(st)"; return }
            if let r = t.refresh_token { Keychain.set(r, for: "refresh") }
            await loadMe()
        } catch {
            message = error.localizedDescription
        }
    }

    func loadMe() async {
        guard let token = Keychain.get("access") else { return }
        let client = Client(serverURL: SNS.v2, configuration: .init(dateTranscoder: FlexibleISO8601()),
                            transport: URLSessionTransport(), middlewares: [BearerMiddleware(token: token)])
        do {
            switch try await client.getMe() {
            case .ok(let ok): name = try ok.body.json.name; message = ""
            case .unauthorized: message = "401（トークンの期限切れ）"
            default: message = "/v2/me が失敗"
            }
        } catch {
            message = error.localizedDescription
        }
    }
}
