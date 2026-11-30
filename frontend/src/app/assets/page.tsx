import { AssetRegister } from "@/features/assets/AssetRegister";

export default async function AssetsModulePage({
  searchParams,
}: {
  searchParams: Promise<{ view?: string }>;
}) {
  const { view } = await searchParams;
  const mode = view === "specifications" || view === "machine-card" || view === "approvals" || view === "deactivation" ? view : "register";
  return <AssetRegister key={mode} mode={mode} />;
}
