import * as Notifications from 'expo-notifications';
import AsyncStorage from '@react-native-async-storage/async-storage';
import { mark } from './lab';

// day88 ステップ6: 通知の許可・APNs の device token・前にいる時の出し方・押した時に開く投稿。
// 結果は mark で Mac の受け口へ送る（token は値を送らず、長さだけ）

// リモートの通知では、expo-notifications は userInfo["body"]（Expo の通知サービスの形）だけを content.data にする。
// APNs へ直に送った payload の一番上のキー（postId）は trigger.payload にしか出ない（day88 ステップ6）
function postIdOf(req: Notifications.NotificationRequest): string {
  const data = req.content.data as any;
  const payload = (req.trigger as any)?.payload;
  return data?.postId ?? payload?.postId ?? '';
}

// 前にいる時に届いた通知を出すか。AsyncStorage の lab.foreground=none で出さない実験（読み込みは起動の時に 1 回）
let foreground = 'banner';
AsyncStorage.getItem('lab.foreground').then((v) => { if (v) foreground = v; });

Notifications.setNotificationHandler({
  handleNotification: async (n) => {
    const show = foreground !== 'none';
    mark('notif_will_present', { postId: postIdOf(n.request), dataKeys: Object.keys(n.request.content.data ?? {}), shown: show });
    return { shouldShowBanner: show, shouldShowList: show, shouldPlaySound: show, shouldSetBadge: false };
  },
});

export async function requestAndRegister() {
  try {
    const r = await Notifications.requestPermissionsAsync();
    mark('notif_auth', { granted: r.granted, status: r.status, ios: r.ios?.status });
  } catch (e) {
    mark('notif_auth', { granted: false, error: String(e) });
  }
  // APNs の宛先（device token）
  try {
    const t = await Notifications.getDevicePushTokenAsync();
    mark('apns_token', { type: t.type, length: String(t.data).length });
  } catch (e) {
    mark('apns_error', { message: String(e) });
  }
  // Expo の通知サービス（EAS）経由の宛先。projectId がないと作れない
  try {
    const t = await Notifications.getExpoPushTokenAsync();
    mark('expo_token', { length: t.data.length });
  } catch (e) {
    mark('expo_token_error', { message: String(e) });
  }
}

// 押した通知の postId を受け取る（止まっている時に押して起動した場合は getLastNotificationResponseAsync で拾う）
export function onOpen(cb: (postId: string) => void) {
  const sub = Notifications.addNotificationResponseReceivedListener((r) => {
    const id = postIdOf(r.notification.request);
    mark('notif_open', { postId: id, via: 'listener' });
    cb(id);
  });
  Notifications.getLastNotificationResponseAsync().then((r) => {
    if (!r) return;
    const id = postIdOf(r.notification.request);
    mark('notif_open', { postId: id, via: 'last_response' });
    Notifications.clearLastNotificationResponseAsync?.(); // 次の起動で同じものを拾い直さない
    cb(id);
  });
  return () => sub.remove();
}
