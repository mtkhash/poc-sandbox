import type { MetadataRoute } from "next";

// PWA の manifest（day87 ステップ1）。/manifest.webmanifest で出し、Next.js が <link rel="manifest"> を付ける。
// Chrome は、名前・192 と 512 のアイコン・start_url・display を見て「インストール」を出す。standalone はアドレスバーのない窓
export default function manifest(): MetadataRoute.Manifest {
  return {
    name: "SNS",
    short_name: "SNS",
    start_url: "/",
    scope: "/",
    display: "standalone",
    background_color: "#ffffff",
    theme_color: "#1d4ed8",
    icons: [
      { src: "/icon-192.png", sizes: "192x192", type: "image/png" },
      { src: "/icon-512.png", sizes: "512x512", type: "image/png" },
    ],
  };
}
