import type { NextConfig } from "next";

const config: NextConfig = {
  poweredByHeader: false,
  devIndicators: false,
  async headers() {
    return [{ source: "/:path*", headers: [
      { key: "X-Content-Type-Options", value: "nosniff" },
      { key: "X-Frame-Options", value: "DENY" },
      { key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
      { key: "Permissions-Policy", value: "camera=(), microphone=(), geolocation=()" },
      { key: "Content-Security-Policy", value: "frame-ancestors 'none'; object-src 'none'; base-uri 'self'" },
    ] }];
  },
  async rewrites() {
    // Hosted traffic uses the /v1 Route Handler with private Cloud Run IAM.
    // Legacy local endpoints and metrics are never exposed by Vercel rewrites.
    if (process.env.VERCEL === "1") return [];
    return [
      {
        source: "/api/:path*",
        destination: `${process.env.NUSA_WORLD_API_URL || "http://127.0.0.1:8081"}/api/:path*`,
      },
      {
        source: "/metrics",
        destination: `${process.env.NUSA_WORLD_API_URL || "http://127.0.0.1:8081"}/metrics`,
      },
    ];
  },
};
export default config;
