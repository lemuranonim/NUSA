import type { Metadata } from "next";
import { Suspense } from "react";
import { NusaProvider } from "../components/nusa-provider";
import { NusaShell } from "../components/nusa-shell";
import { RealtimeSync } from "../components/realtime-sync";
import "./globals.css";
import "./world.css";
import "./economy.css";
import "./governance.css";
import "./community.css";
import "./unified.css";

export const metadata: Metadata = {
  title: "NUSA — Satu dunia, banyak cerita",
  description:
    "Satu karakter dan satu progres di NUSA: aktivitas harian, dunia, ekonomi, komunitas dan pemerintahan yang terhubung.",
  manifest: "/manifest.webmanifest",
};

export default function RootLayout({
  children,
}: Readonly<{ children: React.ReactNode }>) {
  return (
    <html lang="id">
      <body>
        <NusaProvider>
          <RealtimeSync />
          <NusaShell>
            <Suspense
              fallback={<div className="page-content">Menghubungkan Nusa…</div>}
            >
              {children}
            </Suspense>
          </NusaShell>
        </NusaProvider>
      </body>
    </html>
  );
}
