import { AssetWorkflowPage } from "@/features/assets/AssetWorkflowPage";

export default async function AssetDeactivationPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  return <AssetWorkflowPage id={id} section="deactivation" />;
}
