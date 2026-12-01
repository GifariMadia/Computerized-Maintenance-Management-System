"use client";

import Link from "next/link";
import { AssetDetailNavigation } from "./AssetDetailNavigation";
import { AssetWorkflow } from "./AssetWorkflow";
import { ERROR, LINK, type AssetDetail } from "./asset-data";
import { useAssetRead } from "./use-asset-read";

export function AssetWorkflowPage({ id, section }: { id: string; section: "approvals" | "deactivation" }) {
  const { data: asset, error, reload } = useAssetRead<AssetDetail>(`/assets/${encodeURIComponent(id)}`);

  return (
    <div className="space-y-4">
      <Link href={`/assets?view=${section}`} className={`inline-block text-sm ${LINK}`}>Pilih aset lain</Link>
      {error && <p role="alert" className={ERROR}>{error}</p>}
      {!asset && !error && <p role="status">Memuat data aset…</p>}
      {asset && (
        <>
          <div>
            <p className="text-sm text-slate-600">{section === "approvals" ? "Persetujuan aset" : "Penonaktifan aset"}</p>
            <h1 className="mt-1 break-words text-xl font-bold">{asset.name}</h1>
            <p className="mt-1 break-all text-sm text-slate-600">{asset.asset_code}</p>
          </div>
          <AssetDetailNavigation id={asset.id} active={section} />
          <AssetWorkflow asset={asset} onChanged={reload} section={section} />
        </>
      )}
    </div>
  );
}
