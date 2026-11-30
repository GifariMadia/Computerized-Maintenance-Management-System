import Link from "next/link";
import { AssetRegistrationForm } from "@/features/assets/AssetRegistrationForm";
import { LINK } from "@/features/assets/asset-data";

export default function NewAssetPage() {
  return (
    <div className="space-y-4">
      <Link href="/assets" className={LINK}>Kembali ke daftar aset</Link>
      <h2 className="text-xl font-bold">Tambah aset</h2>
      <AssetRegistrationForm />
    </div>
  );
}
