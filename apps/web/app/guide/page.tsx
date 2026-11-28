import type { Metadata } from "next";
import { PlayerGuide } from "../../components/player-guide";

export const metadata: Metadata = {
  title: "Panduan Pemain — NUSA",
  description: "Mulai bermain NUSA: akun, energi, NUS, pekerjaan, pasar, usaha, koperasi, dan pembangunan wilayah.",
};

export default function Page() { return <PlayerGuide />; }
