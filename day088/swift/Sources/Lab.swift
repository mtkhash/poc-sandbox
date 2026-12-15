import Foundation

// day88 ステップ3（実験用）: 起動・投稿の時刻を、Mac で待つ小さな受け口（step3-collect.py、localhost:9988）に送る。
// 受け口がなければ黙って捨てる。時刻は壁時計の ms（シミュレーターは Mac と同じ時計）と、プロセスの開始からの ms
enum Lab {
    // プロセスの開始の時刻（sysctl の kinfo_proc.p_starttime）
    static let processStart: Double = {
        var kinfo = kinfo_proc()
        var size = MemoryLayout<kinfo_proc>.stride
        var mib: [Int32] = [CTL_KERN, KERN_PROC, KERN_PROC_PID, getpid()]
        sysctl(&mib, 4, &kinfo, &size, nil, 0)
        let tv = kinfo.kp_proc.p_un.__p_starttime
        return Double(tv.tv_sec) * 1000 + Double(tv.tv_usec) / 1000
    }()

    static func mark(_ event: String, _ extra: [String: Any] = [:]) {
        let now = Date().timeIntervalSince1970 * 1000
        var body: [String: Any] = ["app": "swift", "ev": event, "t": now, "sinceStart": now - processStart]
        body.merge(extra) { $1 }
        var req = URLRequest(url: URL(string: "http://localhost:9988/ev")!)
        req.httpMethod = "POST"
        req.httpBody = try? JSONSerialization.data(withJSONObject: body)
        // 計る対象の URLSession.shared とは別の、保存しない session で送る
        Self.session.dataTask(with: req).resume()
    }

    private static let session = URLSession(configuration: .ephemeral)
}
