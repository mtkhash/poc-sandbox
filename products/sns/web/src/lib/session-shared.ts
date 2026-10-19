import type { Schemas } from "./api/client";

// ブラウザ ↔ BFF は Cookie、BFF ↔ Go は JWT。どちらの置き場所でも、ブラウザの JS はトークンを読めない
export type Session = {
  userName: string;
  accessToken: string;
  accessExpiresAt: Date;
  refreshToken: string;
};

export const SESSION_TTL_S = 7 * 24 * 60 * 60; // Go のリフレッシュトークンと同じ7日
export const REFRESH_MARGIN_MS = 30_000; // 期限の30秒前から更新する（Go に着く前に切れないように）

export const COOKIE_OPTIONS = {
  httpOnly: true, // JS から読めない
  secure: true, // https でだけ送る（localhost は http でもブラウザが受け取る）
  sameSite: "lax", // 別のサイトからの POST には付かない
  path: "/",
  maxAge: SESSION_TTL_S,
} as const;

export const expiresAt = (pair: Schemas["TokenPair"]) => new Date(Date.now() + pair.expiresIn * 1000);
