import type { Metadata } from "next";
import { MaintenanceWorkspace } from "@/features/maintenance/MaintenanceWorkspace";

export const metadata: Metadata = {
  title: "Modul 3 — Breakdown, PM, Inspeksi & Spare Part | CMMS PT Bintang Toedjoe",
  description:
    "Workbench operasional pemeliharaan CMMS PT Bintang Toedjoe Site Pulogadung (URS 4.1–4.12): Work Orders, Pelaporan Breakdown & Eskalasi K3, Preventive Maintenance, Inspeksi Lapangan, dan Spare Part WO.",
};

export default function MaintenanceModulePage() {
  return <MaintenanceWorkspace />;
}
