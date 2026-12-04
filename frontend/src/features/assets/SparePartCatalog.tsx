"use client";

import { useMemo, useState } from "react";
import type { SparePartItem } from "@/features/maintenance/maintenance-types";
import { ERROR, SECONDARY_BUTTON } from "./asset-data";
import { useAssetRead } from "./use-asset-read";

type SparePartList = { items: SparePartItem[]; mode?: string };
const PAGE_SIZE = 20;

export function SparePartCatalog({ filters }: { filters: string }) {
  const { data, error, reload } = useAssetRead<SparePartList>("/spare-parts");
  const [page, setPage] = useState(1);
  const parts = data?.items;
  const { filteredParts, unsupportedFilters } = useMemo(() => {
    const params = new URLSearchParams(filters);
    const query = (params.get("q") ?? "").trim().toLocaleLowerCase("id-ID");
    const location = (params.get("location") ?? "").trim().toLocaleLowerCase("id-ID");
    const unsupportedFilters = ["area_id", "asset_type", "category", "criticality", "status"]
      .some((key) => Boolean(params.get(key)?.trim()));
    const filteredParts = unsupportedFilters ? [] : (parts ?? []).filter((part) => {
      const matchesQuery = !query || [part.part_code, part.description, part.warehouse_loc ?? ""]
        .some((value) => value.toLocaleLowerCase("id-ID").includes(query));
      const matchesLocation = !location || (part.warehouse_loc ?? "").toLocaleLowerCase("id-ID").includes(location);
      return matchesQuery && matchesLocation;
    });
    return { filteredParts, unsupportedFilters };
  }, [parts, filters]);
  const isQa = process.env.NEXT_PUBLIC_CMMS_QA_MODE === "true";
  const isSimulated = data?.mode && data.mode !== "postgres";
  const visibleParts = filteredParts.slice((page - 1) * PAGE_SIZE, page * PAGE_SIZE);
  const totalPages = Math.ceil(filteredParts.length / PAGE_SIZE);

  return (
    <div className="mt-4 border-t border-slate-200 pt-4" aria-label="Hasil spare part">
      {isQa && (
        <p className="mb-3 rounded-lg border border-amber-200 bg-amber-50 p-3 text-sm text-amber-950">
          Sebagian contoh spare part berasal dari dokumen. Lokasi dicocokkan berdasarkan kode pada daftar Location Part dan perlu diverifikasi di gudang.
        </p>
      )}
      {isSimulated && <p className="mb-3 text-sm text-amber-800">Daftar spare part berasal dari mode simulasi.</p>}
      {error ? (
        <div className="space-y-3">
          <p role="alert" className={ERROR}>Data spare part belum dapat dimuat: {error}</p>
          <button type="button" onClick={reload} className={SECONDARY_BUTTON}>Coba lagi</button>
        </div>
      ) : !parts ? (
        <p role="status" className="text-sm text-slate-600">Memuat spare part…</p>
      ) : (
        <>
          <p role="status" className="mb-3 text-sm text-slate-600">{filteredParts.length} spare part ditemukan.</p>
          {unsupportedFilters && <p className="text-sm text-slate-600">Spare part tidak ditampilkan untuk filter area, jenis, kategori, kekritisan, atau status karena informasi tersebut belum tersedia pada referensi spare part.</p>}
          {!unsupportedFilters && filteredParts.length === 0 && <p className="text-sm text-slate-600">Tidak ada spare part yang sesuai dengan pencarian.</p>}
          {visibleParts.length > 0 && (
            <div className="overflow-x-auto">
              <table className="w-full min-w-[560px] text-left text-sm">
                <thead className="bg-slate-50 text-slate-700">
                  <tr><th scope="col" className="p-3">Aset / spare part</th><th scope="col" className="p-3">Divisi</th><th scope="col" className="p-3">Lokasi</th><th scope="col" className="p-3">Satuan</th></tr>
                </thead>
                <tbody className="divide-y divide-slate-200">
                  {visibleParts.map((part) => (
                    <tr key={part.id}>
                      <td className="p-3"><span className="block font-semibold">{part.description}</span><span className="text-xs text-slate-600">{part.part_code}</span></td>
                      <td className="p-3">Spare Part</td>
                      <td className="p-3">{part.warehouse_loc || "Belum tersedia"}</td>
                      <td className="p-3">{part.unit}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
          {totalPages > 1 && (
            <div className="mt-4 flex flex-wrap items-center gap-2">
              <button type="button" className={SECONDARY_BUTTON} disabled={page === 1} onClick={() => setPage(page - 1)}>Sebelumnya</button>
              <span className="text-sm">Halaman spare part {page} dari {totalPages}</span>
              <button type="button" className={SECONDARY_BUTTON} disabled={page >= totalPages} onClick={() => setPage(page + 1)}>Berikutnya</button>
            </div>
          )}
        </>
      )}
    </div>
  );
}
