import { AssetRegister } from "@/features/assets/AssetRegister";

export default async function AssetsModulePage({
  searchParams,
}: {
  searchParams: Promise<{ view?: string; division_code?: string }>;
}) {
  const { view, division_code } = await searchParams;
  const mode = view === "specifications" || view === "machine-card" || view === "approvals" || view === "deactivation" ? view : "register";
  const initialDivision = view === "spare-parts" || division_code === "SPARE_PART" ? "SPARE_PART" : "";
  return <AssetRegister key={`${mode}-${initialDivision}`} mode={mode} initialDivision={initialDivision} />;
}
