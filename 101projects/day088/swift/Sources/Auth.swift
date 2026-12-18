import AuthenticationServices
import CryptoKit
import Foundation
import Security

// day88 ステップ2: SNS の認可サーバー（day68）に、ネイティブアプリとしてログインする（RFC 8252）。
// 1) 初回だけ DCR で自分を登録（公開クライアント。秘密は持たない）、2) PKCE の verifier を作ってシステムのブラウザで authorize、
// 3) 戻り先 dev.example.snsswift:/callback で code を受け取り、4) verifier と一緒にトークンに換える。宛先（resource）は /v2
enum SNS {
    static let issuer = URL(string: "http://localhost:8100")!
    static let v2 = URL(string: "http://localhost:8101/v2")!
    static let resource = "http://localhost:8101/v2"
    static let scheme = "dev.example.snsswift"
    static let redirect = "dev.example.snsswift:/callback"
}

struct Tokens: Codable, Sendable {
    let access_token: String
    let refresh_token: String?
    let expires_in: Int
    let scope: String?
}

enum AuthError: Error, LocalizedError {
    case server(String)
    case callback(String)
    var errorDescription: String? {
        switch self {
        case .server(let s), .callback(let s): return s
        }
    }
}

// Keychain（OS の金庫）。ThisDeviceOnly: バックアップから別の端末に移らない、AfterFirstUnlock: 起動後に一度解錠すれば裏でも読める
enum Keychain {
    static let service = "dev.example.snsswift"
    // 署名していない .app（CODE_SIGNING_ALLOWED=NO）だと errSecMissingEntitlement（-34018）で入らない（day88 ステップ2）
    @discardableResult
    static func set(_ value: String, for key: String) -> OSStatus {
        let base: [String: Any] = [kSecClass as String: kSecClassGenericPassword, kSecAttrService as String: service, kSecAttrAccount as String: key]
        SecItemDelete(base as CFDictionary)
        var add = base
        add[kSecValueData as String] = Data(value.utf8)
        add[kSecAttrAccessible as String] = kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly
        return SecItemAdd(add as CFDictionary, nil)
    }
    static func get(_ key: String) -> String? {
        let q: [String: Any] = [kSecClass as String: kSecClassGenericPassword, kSecAttrService as String: service, kSecAttrAccount as String: key,
                                kSecReturnData as String: true, kSecMatchLimit as String: kSecMatchLimitOne]
        var out: AnyObject?
        guard SecItemCopyMatching(q as CFDictionary, &out) == errSecSuccess, let d = out as? Data else { return nil }
        return String(data: d, encoding: .utf8)
    }
    static func remove(_ key: String) {
        SecItemDelete([kSecClass as String: kSecClassGenericPassword, kSecAttrService as String: service, kSecAttrAccount as String: key] as CFDictionary)
    }
}

enum PKCE {
    static func verifier() -> String {
        var b = [UInt8](repeating: 0, count: 32)
        _ = SecRandomCopyBytes(kSecRandomDefault, b.count, &b)
        return Data(b).base64URL
    }
    static func challenge(_ v: String) -> String { Data(SHA256.hash(data: Data(v.utf8))).base64URL }
}

extension Data {
    var base64URL: String {
        base64EncodedString().replacingOccurrences(of: "+", with: "-").replacingOccurrences(of: "/", with: "_").replacingOccurrences(of: "=", with: "")
    }
}

enum OAuth {
    // client_id は秘密ではない（公開クライアント）ので UserDefaults でよい
    static func clientID() async throws -> String {
        if let id = UserDefaults.standard.string(forKey: "sns.client_id") { return id }
        var req = URLRequest(url: SNS.issuer.appending(path: "oauth/register"))
        req.httpMethod = "POST"
        req.setValue("application/json", forHTTPHeaderField: "Content-Type")
        req.httpBody = try JSONSerialization.data(withJSONObject: [
            "client_name": "SNS（SwiftUI）", "redirect_uris": [SNS.redirect], "application_type": "native",
            "grant_types": ["authorization_code", "refresh_token"], "token_endpoint_auth_method": "none",
        ])
        let (data, res) = try await URLSession.shared.data(for: req)
        guard (res as? HTTPURLResponse)?.statusCode == 201,
              let id = (try JSONSerialization.jsonObject(with: data) as? [String: Any])?["client_id"] as? String
        else { throw AuthError.server("登録できません: " + String(decoding: data, as: UTF8.self)) }
        UserDefaults.standard.set(id, forKey: "sns.client_id")
        return id
    }

    static func authorizeURL(clientID: String, challenge: String, state: String) -> URL {
        var c = URLComponents(url: SNS.issuer.appending(path: "oauth/authorize"), resolvingAgainstBaseURL: false)!
        c.queryItems = [
            .init(name: "response_type", value: "code"), .init(name: "client_id", value: clientID),
            .init(name: "redirect_uri", value: SNS.redirect), .init(name: "code_challenge", value: challenge),
            .init(name: "code_challenge_method", value: "S256"), .init(name: "state", value: state),
            .init(name: "scope", value: "read write"), .init(name: "resource", value: SNS.resource),
        ]
        return c.url!
    }

    static func token(_ form: [String: String]) async throws -> Tokens {
        var req = URLRequest(url: SNS.issuer.appending(path: "oauth/token"))
        req.httpMethod = "POST"
        req.setValue("application/x-www-form-urlencoded", forHTTPHeaderField: "Content-Type")
        var c = URLComponents()
        c.queryItems = form.map { .init(name: $0.key, value: $0.value) }
        req.httpBody = Data((c.percentEncodedQuery ?? "").replacingOccurrences(of: "+", with: "%2B").utf8)
        let (data, res) = try await URLSession.shared.data(for: req)
        guard (res as? HTTPURLResponse)?.statusCode == 200 else { throw AuthError.server("トークン: " + String(decoding: data, as: UTF8.self)) }
        return try JSONDecoder().decode(Tokens.self, from: data)
    }

    // callback の URL から code を取り出す。state と iss（RFC 9207）が合わなければ使わない
    static func code(from url: URL, state: String) throws -> String {
        let q = URLComponents(url: url, resolvingAgainstBaseURL: false)?.queryItems ?? []
        func v(_ n: String) -> String? { q.first { $0.name == n }?.value }
        if let e = v("error") { throw AuthError.callback("拒否: \(e)") }
        guard v("state") == state else { throw AuthError.callback("state が違います") }
        if let iss = v("iss"), iss != SNS.issuer.absoluteString { throw AuthError.callback("iss が違います: \(iss)") }
        guard let code = v("code") else { throw AuthError.callback("code がありません") }
        return code
    }
}

// day88 ステップ3: 起動のたびにログインし直さないよう、保存したトークンを使い回す。アクセストークンは 10 分なので、
// 期限の 30 秒前を過ぎていたら refresh で取り直す。refresh は使うたびに替わる（2 回目は系列ごと止まる。day68）ので、新しい方を保存し直す
enum Session {
    static func save(_ t: Tokens) -> OSStatus {
        let st = Keychain.set(t.access_token, for: "access")
        if let r = t.refresh_token { Keychain.set(r, for: "refresh") }
        UserDefaults.standard.set(Date().timeIntervalSince1970 + Double(t.expires_in), forKey: "sns.access_exp")
        return st
    }

    // refresh は 1 本だけ飛ばす（single-flight）。同じ refresh を 2 回送ると、SNS は 2 回目を使い回しと見て系列ごと止める。
    // RN で、一覧の読み込みと onEndReached が同時に refresh してログアウトされた（day88 ステップ3）。メインアクターに載せて、走っている Task を共有する
    @MainActor private static var inflight: Task<String?, Error>?

    @MainActor
    static func validAccess() async throws -> String? {
        if let t = inflight { return try await t.value }
        let t = Task { try await fresh() }
        inflight = t
        defer { inflight = nil }
        return try await t.value
    }

    private static func fresh() async throws -> String? {
        let exp = UserDefaults.standard.double(forKey: "sns.access_exp")
        if let a = Keychain.get("access"), exp - 30 > Date().timeIntervalSince1970 { return a }
        guard let r = Keychain.get("refresh"), let id = UserDefaults.standard.string(forKey: "sns.client_id") else { return nil }
        let t = try await OAuth.token(["grant_type": "refresh_token", "refresh_token": r, "client_id": id, "resource": SNS.resource])
        _ = save(t)
        return t.access_token
    }

    static func clear() {
        Keychain.remove("access"); Keychain.remove("refresh")
        UserDefaults.standard.removeObject(forKey: "sns.access_exp")
    }
}
