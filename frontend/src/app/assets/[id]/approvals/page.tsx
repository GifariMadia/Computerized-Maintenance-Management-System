import { AssetWorkflowPage } from "@/features/assets/AssetWorkflowPage";

export default async function AssetApprovalsPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  return <AssetWorkflowPage id={id} section="approvals" />;
}
