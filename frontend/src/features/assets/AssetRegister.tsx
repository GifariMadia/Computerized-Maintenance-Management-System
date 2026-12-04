"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState, type FormEvent } from "react";
import { apiFetch } from "@/lib/api-client";
import {
  BUTTON, CONTROL, CRITICALITIES, ERROR, LINK, PANEL, SECONDARY_BUTTON, STATUSES,
  optionLabel, type Area, type Asset, type AssetDetail, type Division,
} from "./asset-data";
import { useAssetRead } from "./use-asset-read";
import { AssetQRCamera } from "./AssetQRCamera";
import { SparePartCatalog } from "./SparePartCatalog";

type Mode = "register" | "specifications" | "machine-card" | "approvals" | "deactivation";
type AssetList = { items: Asset[]; page: number; page_size: number; total: number };

const TITLES: Record<Mode, string> = {
  register: "Daftar aset",
  specifications: "Spesifikasi mesin",
  "machine-card": "Kartu mesin",
  approvals: "Persetujuan aset",
  deactivation: "Penonaktifan aset",
};

function assetPath(id: string, mode: Mode) {
  const path = `/assets/${id}`;
  if (mode === "machine-card") return `${path}/machine-card`;
  if (mode === "approvals") return `${path}/approvals`;
  if (mode === "deactivation") return `${path}/deactivation`;
  return path;
}

function AssetActions({ asset, mode }: { asset: Asset; mode: Mode }) {
  if (mode === "register") {
    return (
      <>
        <Link href={assetPath(asset.id, "specifications")} className={`block py-1 ${LINK}`}>Spesifikasi &amp; tindakan</Link>
        <Link href={assetPath(asset.id, "machine-card")} className={`block py-1 ${LINK}`}>Kartu mesin</Link>
      </>
    );
  }
  if (mode === "deactivation" && asset.status === "DEACTIVATED") {
    return <span className="text-slate-600">Sudah nonaktif</span>;
  }
  return <Link href={assetPath(asset.id, mode)} className={`block py-1 ${LINK}`}>Buka {TITLES[mode].toLowerCase()}</Link>;
}

export function AssetRegister({ mode, initialDivision = "" }: { mode: Mode; initialDivision?: string }) {
  const router = useRouter();
  const [query, setQuery] = useState(initialDivision ? `division_code=${encodeURIComponent(initialDivision)}` : "");
  const [page, setPage] = useState(1);
  const [qrError, setQRError] = useState("");
  const [readingQR, setReadingQR] = useState(false);
  const [cameraOpen, setCameraOpen] = useState(false);
  const { data: divisions } = useAssetRead<Division[]>("/core/divisions");
  const { data: refs } = useAssetRead<{ areas: Area[] }>("/assets/references");
  const { data, error } = useAssetRead<AssetList>(`/assets?page=${page}&page_size=20&${query}`);
  const selectedDivision = new URLSearchParams(query).get("division_code");
  const showSpareParts = mode === "register" && (!selectedDivision || selectedDivision === "SPARE_PART");

  function submitFilters(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const filters = new URLSearchParams();
    for (const [name, value] of new FormData(event.currentTarget)) {
      if (typeof value === "string" && value.trim()) filters.set(name, value.trim());
    }
    setPage(1);
    setQuery(filters.toString());
  }

  async function resolveQR(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const qr = String(new FormData(event.currentTarget).get("qr") ?? "").trim();
    await findAssetByQR(qr);
  }

  async function findAssetByQR(qr: string) {
    if (!qr) return;
    setQRError("");
    setReadingQR(true);
    try {
      const result = await apiFetch<AssetDetail>(`/assets/qr/${encodeURIComponent(qr)}`);
      if (result.success && result.data) {
        router.push(assetPath(result.data.id, mode));
      } else {
        setQRError(result.error?.message ?? "Aset dengan kode QR tersebut belum ditemukan.");
      }
    } catch {
      setQRError("Pencarian QR gagal. Coba lagi.");
    } finally {
      setReadingQR(false);
    }
  }

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h2 className="text-xl font-bold">{TITLES[mode]}</h2>
        <Link href="/assets/new" className={BUTTON}>Tambah aset</Link>
      </div>
      {mode !== "register" && <p className="text-sm text-slate-600">Pilih aset untuk membuka {TITLES[mode].toLowerCase()}.</p>}

      <section className={PANEL} aria-label="Pencarian dan filter aset">
        <form onSubmit={submitFilters} className="space-y-3">
          <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
            <label className="text-sm font-medium">
              Kode atau nama aset
              <input name="q" className={CONTROL} placeholder="Contoh: TEST-M2-001" />
            </label>
            <label className="text-sm font-medium">
              Divisi
              <select name="division_code" className={CONTROL} defaultValue={initialDivision}>
                <option value="">Semua divisi</option>
                {divisions?.map(({ code, name }) => <option key={code} value={code}>{name}</option>)}
              </select>
            </label>
            <label className="text-sm font-medium">
              Area
              <select name="area_id" className={CONTROL}>
                <option value="">Semua area</option>
                {refs?.areas.map(({ id, name }) => <option key={id} value={id}>{name}</option>)}
              </select>
            </label>
            <label className="text-sm font-medium">
              Lokasi atau lini
              <input name="location" className={CONTROL} />
            </label>
            <label className="text-sm font-medium">
              Jenis aset
              <input name="asset_type" className={CONTROL} />
            </label>
            <label className="text-sm font-medium">
              Kategori
              <input name="category" className={CONTROL} />
            </label>
            <label className="text-sm font-medium">
              Tingkat kekritisan
              <select name="criticality" className={CONTROL}>
                <option value="">Semua tingkat</option>
                {CRITICALITIES.map(({ value, label }) => <option key={value} value={value}>{label}</option>)}
              </select>
            </label>
            <label className="text-sm font-medium">
              Status
              <select name="status" className={CONTROL}>
                <option value="">Semua status</option>
                {STATUSES.map(({ value, label }) => <option key={value} value={value}>{label}</option>)}
              </select>
            </label>
          </div>
          <div className="flex flex-wrap gap-2">
            <button type="submit" className={BUTTON}>Cari aset</button>
            <button type="reset" className={SECONDARY_BUTTON} onClick={() => { setPage(1); setQuery(""); }}>Bersihkan filter</button>
          </div>
        </form>
        <form onSubmit={resolveQR} className="mt-5 space-y-2 border-t border-slate-200 pt-4">
          <label htmlFor="asset-qr" className="block text-sm font-medium">Pindai atau masukkan nilai QR/barcode</label>
          <div className="flex flex-wrap gap-2">
            <input id="asset-qr" name="qr" required className={`${CONTROL} min-w-44 flex-1`} />
            <button type="submit" className={SECONDARY_BUTTON} disabled={readingQR}>
              {readingQR ? "Mencari…" : "Buka aset"}
            </button>
          </div>
          <p className="text-xs text-slate-600">Arahkan kursor ke kolom ini sebelum memakai alat pemindai.</p>
          {qrError && <p role="alert" className={ERROR}>{qrError}</p>}
        </form>
        {cameraOpen ? (
          <AssetQRCamera
            onClose={() => setCameraOpen(false)}
            onScan={(qr) => {
              setCameraOpen(false);
              void findAssetByQR(qr);
            }}
          />
        ) : (
          <button type="button" className={`${SECONDARY_BUTTON} mt-3`} disabled={readingQR} onClick={() => setCameraOpen(true)}>
            Pindai QR dengan kamera
          </button>
        )}
      </section>

      <section className={PANEL} aria-label="Hasil pencarian aset">
        {error && <p role="alert" className={ERROR}>{error}</p>}
        {!data && !error && <p role="status">Memuat daftar aset…</p>}
        {data && (
          <>
            {(data.total > 0 || !showSpareParts) && <p className="mb-3 text-sm text-slate-600" role="status">{data.total} aset terdaftar ditemukan.</p>}
            {!!data.items.length && (
              <>
              <ul className="space-y-3 md:hidden">
                {data.items.map((asset) => (
                  <li key={asset.id} className="min-w-0 rounded-lg border border-slate-200 p-4 text-sm">
                    <p className="break-words font-semibold [overflow-wrap:anywhere]">{asset.name}</p>
                    <p className="mt-1 text-xs text-slate-600 [overflow-wrap:anywhere]">{asset.asset_code}</p>
                    <dl className="mt-3 grid grid-cols-2 gap-3">
                      <div className="min-w-0"><dt className="text-slate-600">Divisi / area</dt><dd className="[overflow-wrap:anywhere]">{asset.division_name}{asset.area_name && ` / ${asset.area_name}`}</dd></div>
                      <div className="min-w-0"><dt className="text-slate-600">Kategori</dt><dd className="[overflow-wrap:anywhere]">{asset.category}</dd></div>
                      <div className="min-w-0"><dt className="text-slate-600">Kekritisan</dt><dd>{optionLabel(CRITICALITIES, asset.criticality)}</dd></div>
                      <div className="min-w-0"><dt className="text-slate-600">Status</dt><dd>{optionLabel(STATUSES, asset.status)}</dd></div>
                    </dl>
                    <div className="mt-3 border-t border-slate-200 pt-2">
                      <AssetActions asset={asset} mode={mode} />
                    </div>
                  </li>
                ))}
              </ul>
              <div className="hidden overflow-x-auto md:block">
                <table className="w-full text-left text-sm">
                  <thead className="bg-slate-50 text-slate-700">
                    <tr>
                      <th scope="col" className="p-3">Aset</th>
                      <th scope="col" className="p-3">Divisi / area</th>
                      <th scope="col" className="p-3">Kategori</th>
                      <th scope="col" className="p-3">Kekritisan</th>
                      <th scope="col" className="p-3">Status</th>
                      <th scope="col" className="p-3">Tindakan</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-slate-200">
                    {data.items.map((asset) => (
                      <tr key={asset.id}>
                        <td className="p-3">
                          <span className="block font-semibold">{asset.name}</span>
                          <span className="text-xs text-slate-600">{asset.asset_code}</span>
                        </td>
                        <td className="p-3">{asset.division_name}{asset.area_name && ` / ${asset.area_name}`}</td>
                        <td className="p-3">{asset.category}</td>
                        <td className="p-3">{optionLabel(CRITICALITIES, asset.criticality)}</td>
                        <td className="p-3">{optionLabel(STATUSES, asset.status)}</td>
                        <td className="space-y-2 p-3">
                          <AssetActions asset={asset} mode={mode} />
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
              </>
            )}
            {data.total > data.page_size && (
              <div className="mt-4 flex flex-wrap items-center gap-2">
                <button type="button" className={SECONDARY_BUTTON} disabled={page === 1} onClick={() => setPage(page - 1)}>Sebelumnya</button>
                <span className="text-sm">Halaman {data.page} dari {Math.ceil(data.total / data.page_size)}</span>
                <button type="button" className={SECONDARY_BUTTON} disabled={data.page * data.page_size >= data.total} onClick={() => setPage(page + 1)}>Berikutnya</button>
              </div>
            )}
          </>
        )}
        {showSpareParts && <SparePartCatalog key={query} filters={query} />}
      </section>
    </div>
  );
}
