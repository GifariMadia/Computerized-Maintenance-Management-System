import type { Metadata } from "next";
import { MaintenanceWorkspace } from "@/features/maintenance/MaintenanceWorkspace";

export const metadata: Metadata = {
  title: "Modul 3 — Breakdown, PM, Inspeksi & Spare Part | CMMS PT Bintang Toedjoe",
  description:
    "Workbench operasional pemeliharaan CMMS PT Bintang Toedjoe Site Pulogadung: Work Orders, Pelaporan Breakdown & Eskalasi K3, Preventive Maintenance, Inspeksi Lapangan, dan Spare Part WO.",
};

export default async function MaintenanceModulePage({ searchParams }: { searchParams: Promise<{ asset_id?: string; tab?: string }> }) {
  const { asset_id, tab } = await searchParams;
  return <MaintenanceWorkspace key={asset_id ?? "all"} initialAssetId={asset_id} tab={tab} />;
}
