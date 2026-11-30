import { AssetSpecifications } from "@/features/assets/AssetSpecifications";

export default async function AssetPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  return <AssetSpecifications id={id} />;
}
