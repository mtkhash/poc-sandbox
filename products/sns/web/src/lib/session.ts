import "server-only";
import { cache } from "react";
import * as cookieStore from "./session-cookie";
import * as dbStore from "./session-db";

// トークンの組の置き場所を、環境変数で切り替える（ステップ3で比べた）。既定は BFF の表（db）
export const sessionStore = process.env.BFF_SESSION_STORE === "cookie" ? "cookie" : "db";
const store = sessionStore === "cookie" ? cookieStore : dbStore;

export type { Session } from "./session-shared";
export const startSession = store.startSession;
export const endSession = store.endSession;
export const renewAfter401 = store.renewAfter401;
export const replaceSession = store.replaceSession;
// 1つのリクエストの中で1回だけ読む（React の cache。レイアウトとページの両方から呼ぶので、そのままだと2回読み、2回リフレッシュしうる）
export const readSession = cache(store.readSession);
