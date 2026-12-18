import SwiftUI
import UIKit
import UserNotifications

// day88 ステップ6: 通知の許可・APNs の device token・前にいる時の出し方・押した時に開く投稿。
// 結果は Lab.mark で Mac の受け口へ送る（token は値を送らず、長さだけ）
@MainActor
final class PushCenter: NSObject, ObservableObject {
    static let shared = PushCenter()
    // 押した通知の postId。ContentView がこれを見て、その投稿へ飛んで強調する
    @Published var openedPostId: String?
}

final class AppDelegate: NSObject, UIApplicationDelegate, UNUserNotificationCenterDelegate {
    func application(_ application: UIApplication,
                     didFinishLaunchingWithOptions launchOptions: [UIApplication.LaunchOptionsKey: Any]? = nil) -> Bool {
        // 止まっている時に通知を押して起動した場合も、didReceive が呼ばれるよう、起動の中で delegate を決める
        UNUserNotificationCenter.current().delegate = self
        Task { await Self.requestAndRegister() }
        return true
    }

    static func requestAndRegister() async {
        let c = UNUserNotificationCenter.current()
        do {
            let granted = try await c.requestAuthorization(options: [.alert, .sound, .badge])
            let s = await c.notificationSettings()
            Lab.mark("notif_auth", ["granted": granted, "status": s.authorizationStatus.rawValue])
        } catch {
            let e = error as NSError
            Lab.mark("notif_auth", ["granted": false, "error": "\(e.domain) \(e.code) \(e.localizedDescription)"])
        }
        // 許可とは別に、APNs の宛先（device token）を頼む。結果は下の didRegister / didFail
        await MainActor.run { UIApplication.shared.registerForRemoteNotifications() }
        Lab.mark("apns_register_called")
    }

    func application(_ application: UIApplication, didRegisterForRemoteNotificationsWithDeviceToken deviceToken: Data) {
        Lab.mark("apns_token", ["bytes": deviceToken.count])
    }

    func application(_ application: UIApplication, didFailToRegisterForRemoteNotificationsWithError error: Error) {
        let e = error as NSError
        Lab.mark("apns_error", ["domain": e.domain, "code": e.code, "message": e.localizedDescription])
    }

    // 前にいる時に届いた。既定（何も返さない）では OS は出さない。lab.foreground=none で出さない実験。
    // async 版は Swift 6 で UNNotification（Sendable でない）を main actor へ渡せずコンパイルが止まるので、completion handler 版（day88 ステップ6）
    nonisolated func userNotificationCenter(_ center: UNUserNotificationCenter, willPresent notification: UNNotification,
                                            withCompletionHandler completionHandler: @escaping (UNNotificationPresentationOptions) -> Void) {
        let show = UserDefaults.standard.string(forKey: "lab.foreground") != "none"
        Lab.mark("notif_will_present", ["postId": notification.request.content.userInfo["postId"] as? String ?? "", "shown": show])
        completionHandler(show ? [.banner, .list, .sound] : [])
    }

    // 通知を押した
    nonisolated func userNotificationCenter(_ center: UNUserNotificationCenter, didReceive response: UNNotificationResponse,
                                            withCompletionHandler completionHandler: @escaping () -> Void) {
        let id = response.notification.request.content.userInfo["postId"] as? String
        Lab.mark("notif_open", ["postId": id ?? ""])
        Task { @MainActor in PushCenter.shared.openedPostId = id }
        completionHandler()
    }
}
