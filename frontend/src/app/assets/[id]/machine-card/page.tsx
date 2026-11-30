import { MachineCard } from "@/features/assets/MachineCard";

export default async function MachineCardPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  return <MachineCard id={id} />;
}
