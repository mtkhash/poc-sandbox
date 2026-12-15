import AuthenticationServices
import HTTPTypes
import OpenAPIRuntime
import OpenAPIURLSession
import SwiftUI

// day88 ステップ2: システムのブラウザ（ASWebAuthenticationSession）でログインし、Keychain のトークンで /v2 を呼ぶ
// day88 ステップ3: タイムライン（List、下端で次のページ）と投稿。起動・投稿の時刻を Lab.mark で送る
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

typealias Post = Components.Schemas.Post

struct ContentView: View {
    @Environment(\.webAuthenticationSession) private var webAuth
    @State private var loggedIn = false
    @State private var posts: [Post] = []
    @State private var cursor: String?
    @State private var loading = false
    @State private var draft = ""
    @State private var message = ""
    @State private var busy = false
    @State private var firstRowMarked = false
    @State private var postStarted: Double?
    @State private var postedID: String?

    var body: some View {
        NavigationStack {
            List {
                if loggedIn {
                    HStack {
                        TextField("いまどうしてる？", text: $draft).accessibilityIdentifier("draft")
                        Button("投稿") { Task { await send() } }
                            .accessibilityIdentifier("send")
                            .disabled(busy || draft.trimmingCharacters(in: .whitespaces).isEmpty)
                    }
                } else {
                    Button("SNS でログイン") { Task { await login() } }
                        .accessibilityIdentifier("login")
                        .disabled(busy)
                }
                if !message.isEmpty { Text(message).foregroundStyle(.red).accessibilityIdentifier("error") }
                ForEach(posts, id: \.id) { p in
                    VStack(alignment: .leading, spacing: 4) {
                        Text("\(p.author.displayName) @\(p.author.name)").font(.caption).foregroundStyle(.secondary)
                        Text(p.body)
                    }
                    .onAppear { rowAppeared(p) }
                }
                if loading { ProgressView() }
            }
            .navigationTitle("SNS（SwiftUI）")
            .onAppear { Lab.mark("first_screen") }
            .task { await start() }
        }
    }

    func client() async throws -> Client? {
        guard let token = try await Session.validAccess() else { return nil }
        return Client(serverURL: SNS.v2, configuration: .init(dateTranscoder: FlexibleISO8601()),
                      transport: URLSessionTransport(), middlewares: [BearerMiddleware(token: token)])
    }

    func start() async {
        do {
            guard try await client() != nil else { return }
            loggedIn = true
            await loadMore()
        } catch {
            message = error.localizedDescription
        }
    }

    func rowAppeared(_ p: Post) {
        if !firstRowMarked, p.id == posts.first?.id {
            firstRowMarked = true
            Lab.mark("first_row", ["count": posts.count])
        }
        if let started = postStarted, p.id == postedID {
            Lab.mark("post_shown", ["ms": Date().timeIntervalSince1970 * 1000 - started])
            postStarted = nil
        }
        // 最後の行が見えたら次のページ
        if p.id == posts.last?.id, cursor != nil { Task { await loadMore() } }
        if p.id == posts.last?.id, cursor == nil { Lab.mark("end", ["count": posts.count]) }
    }

    func loadMore() async {
        guard !loading else { return }
        if !posts.isEmpty, cursor == nil { return }
        loading = true
        defer { loading = false }
        do {
            guard let c = try await client() else { return }
            switch try await c.getTimeline(query: .init(limit: 50, cursor: cursor)) {
            case .ok(let ok):
                let page = try ok.body.json
                posts += page.items
                cursor = page.nextCursor
            case .unauthorized: message = "401（ログインし直してください）"
            default: message = "/v2/timeline が失敗"
            }
        } catch {
            message = error.localizedDescription
        }
    }

    func send() async {
        busy = true
        defer { busy = false }
        let started = Date().timeIntervalSince1970 * 1000
        do {
            guard let c = try await client() else { return }
            switch try await c.createPost(body: .json(.init(body: draft))) {
            case .created(let created):
                let p = try created.body.json
                postStarted = started
                postedID = p.id
                posts.insert(p, at: 0)
                draft = ""
            default: message = "投稿が失敗"
            }
        } catch {
            message = error.localizedDescription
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
            let st = Session.save(t)
            if st != errSecSuccess { message = "Keychain に入れられません: \(st)"; return }
            await start()
        } catch {
            message = error.localizedDescription
        }
    }
}
