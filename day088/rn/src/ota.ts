// day88 ステップ5（実験用）: どの JS で動いているかの印。OTA の実験では、ここを v2 にして `npx expo export -p ios` で書き出し、
// 自前の更新サーバー（../updates-server）に置く。BROKEN を true にした書き出しは、読み込んだ直後に throw する（壊れた更新）
import * as Updates from 'expo-updates';
import { mark } from './lab';

export const OTA_LABEL = 'v1';
const BROKEN = false;

if (BROKEN) throw new Error('day88: 壊れた更新');

export function markOta() {
  mark('ota', {
    label: OTA_LABEL,
    updateId: Updates.updateId ?? null,
    isEmbeddedLaunch: Updates.isEmbeddedLaunch,
    isEmergencyLaunch: Updates.isEmergencyLaunch,
    emergencyLaunchReason: Updates.emergencyLaunchReason ?? null,
    runtimeVersion: Updates.runtimeVersion ?? null,
  });
}
