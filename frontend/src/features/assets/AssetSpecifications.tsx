"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState, type FormEvent } from "react";
import { API_BASE_URL, apiFetch, formatWIB } from "@/lib/api-client";
import {
  BUTTON, CONTROL, CRITICALITIES, ERROR, LINK, PANEL, SECONDARY_BUTTON, STATUSES, SUCCESS,
  optionLabel, valueText, type AssetDetail, type AssetDocument,
} from "./asset-data";
import { AssetRegistrationForm } from "./AssetRegistrationForm";
import { AssetDetailNavigation } from "./AssetDetailNavigation";
import { useAssetRead } from "./use-asset-read";

const DOCUMENT_TYPES = [
  { value: "PHOTO", label: "Foto kondisi" },
  { value: "MANUAL", label: "Manual" },
  { value: "DATASHEET", label: "Datasheet" },
  { value: "TECHNICAL_DRAWING", label: "Gambar teknis" },
  { value: "CERTIFICATE", label: "Sertifikat" },
  { value: "OTHER", label: "Lainnya" },
];

export function AssetSpecifications({ id }: { id: string }) {
  const router = useRouter();
  const { data: asset, error, reload } = useAssetRead<AssetDetail>(`/assets/${encodeURIComponent(id)}`);
  const [editMessage, setEditMessage] = useState("");
  const loadedId = asset?.id;

  useEffect(() => {
    if (!loadedId) return;
    if (window.location.hash === "#approval-requests") {
      router.replace(`/assets/${encodeURIComponent(loadedId)}/approvals`);
    } else if (window.location.hash === "#deactivate-asset") {
      router.replace(`/assets/${encodeURIComponent(loadedId)}/deactivation`);
    }
  }, [loadedId, router]);

  function onEditSaved(requestPending: boolean) {
    setEditMessage(requestPending ? "Perubahan diajukan untuk persetujuan." : "Perubahan berhasil disimpan.");
    reload();
  }

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center gap-4 text-sm">
        <Link href="/assets" className={LINK}>Daftar aset</Link>
      </div>
      {error && <p className={ERROR} role="alert">{error}</p>}
      {!asset && !error && <p role="status">Memuat spesifikasi mesin…</p>}
      {asset && (
        <>
          <section className={PANEL}>
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div>
                <h2 className="text-xl font-bold">{asset.name}</h2>
                <p className="text-sm text-slate-600">{asset.asset_code} · {optionLabel(STATUSES, asset.status)}</p>
              </div>
              <button type="button" className={SECONDARY_BUTTON} onClick={reload}>Muat ulang data aset</button>
            </div>
            <dl className="mt-4 grid gap-3 text-sm sm:grid-cols-2 lg:grid-cols-3">
              {[
                ["Divisi", asset.division_name], ["Area", asset.area_name], ["Lokasi rinci", asset.location_detail],
                ["Lini", asset.line_name], ["Jenis aset", asset.asset_type], ["Kategori", asset.category],
                ["Pabrikan", asset.manufacturer], ["Model", asset.model], ["Nomor seri", asset.serial_number],
                ["Tahun pembuatan", asset.manufacture_year], ["Tanggal pemasangan", asset.installation_date?.slice(0, 10)],
                ["Nilai QR/barcode", asset.qr_code_value], ["Jam operasi", asset.operating_hours], ["Terkait GxP", asset.is_gxp_relevant],
                ["Kekritisan", optionLabel(CRITICALITIES, asset.criticality)],
              ].map(([label, value]) => (
                <div key={String(label)} className="min-w-0">
                  <dt className="text-slate-600">{label}</dt>
                  <dd className="break-words font-medium">{valueText(value)}</dd>
                </div>
              ))}
            </dl>
            {asset.deactivated_at && (
              <p className="mt-4 text-sm">Nonaktif sejak {formatWIB(asset.deactivated_at)}. {asset.deactivation_note}</p>
            )}
          </section>

          <AssetDetailNavigation id={asset.id} active="specifications" />

          <section className={PANEL}>
            <h3 className="text-lg font-bold">Spesifikasi mesin</h3>
            {Object.keys(asset.technical_specs).length ? (
              <dl className="mt-3 divide-y divide-slate-200 text-sm">
                {Object.entries(asset.technical_specs).map(([label, value]) => (
                  <div key={label} className="grid gap-1 py-2 sm:grid-cols-2">
                    <dt className="break-words font-medium">{label}</dt>
                    <dd className="break-words">{valueText(value)}</dd>
                  </div>
                ))}
              </dl>
            ) : <p className="mt-2 text-sm text-slate-600">Belum ada parameter teknis.</p>}
          </section>

          <AssetPhotos asset={asset} onSaved={reload} />

          <AssetDocuments asset={asset} onSaved={reload} />

          {asset.status !== "DEACTIVATED" && (
            <details className={PANEL}>
              <summary className="cursor-pointer font-semibold">Ubah data aset</summary>
              <AssetRegistrationForm key={`${asset.id}-${asset.version}`} asset={asset} onSaved={onEditSaved} />
              {editMessage && <p role="status" className={`mt-3 ${SUCCESS}`}>{editMessage}</p>}
            </details>
          )}
        </>
      )}
    </div>
  );
}

function AssetPhotos({ asset, onSaved }: { asset: AssetDetail; onSaved: () => void }) {
  const [saving, setSaving] = useState(false);
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");
  const photos = asset.documents.filter((document) => document.doc_type === "PHOTO");

  async function uploadPhoto(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = event.currentTarget;
    const file = new FormData(form).get("photo");
    setMessage("");
    setError("");
    if (!(file instanceof File) || !file.size) {
      setError("Pilih foto yang akan diunggah.");
      return;
    }
    if (file.size > 10 * 1024 * 1024) {
      setError("Ukuran foto maksimal 10 MiB.");
      return;
    }

    const fields = new FormData();
    fields.set("file", file);
    fields.set("doc_type", "PHOTO");
    fields.set("title", Array.from(file.name.trim() || "Foto aset").slice(0, 200).join(""));
    setSaving(true);
    try {
      const result = await apiFetch<AssetDocument>(`/assets/${asset.id}/documents`, { method: "POST", body: fields });
      if (!result.success) {
        setError(result.error?.message ?? "Foto gagal diunggah.");
        return;
      }
      form.reset();
      setMessage("Foto berhasil ditambahkan.");
      onSaved();
    } catch {
      setError("Gagal menghubungi API.");
    } finally {
      setSaving(false);
    }
  }

  return (
    <section className={PANEL} aria-labelledby="asset-photos">
      <h3 id="asset-photos" className="text-lg font-bold">Foto aset</h3>
      {photos.length ? (
        <ul className="mt-3 grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {photos.map((photo) => (
            <li key={photo.id} className="min-w-0">
              <AssetPhoto assetId={asset.id} photo={photo} />
            </li>
          ))}
        </ul>
      ) : <p className="mt-2 text-sm text-slate-600">Belum ada foto untuk aset ini.</p>}
      {asset.status !== "DEACTIVATED" && (
        <form onSubmit={uploadPhoto} className="mt-4 space-y-3 border-t border-slate-200 pt-4">
          <label className="block text-sm font-medium">
            Pilih foto aset
            <input name="photo" type="file" accept="image/jpeg,image/png,image/webp" className={CONTROL} required disabled={saving} />
          </label>
          <p className="text-xs text-slate-600">JPEG, PNG, atau WebP, maksimal 10 MiB.</p>
          <button type="submit" className={BUTTON} disabled={saving}>{saving ? "Mengunggah…" : "Tambahkan foto"}</button>
          {message && <p role="status" className={SUCCESS}>{message}</p>}
          {error && <p role="alert" className={ERROR}>{error}</p>}
        </form>
      )}
    </section>
  );
}

function AssetPhoto({ assetId, photo }: { assetId: string; photo: AssetDocument }) {
  const [src, setSrc] = useState("");
  const [error, setError] = useState(false);
  const url = `${API_BASE_URL}/assets/${encodeURIComponent(assetId)}/documents/${encodeURIComponent(photo.id)}`;

  useEffect(() => {
    const controller = new AbortController();
    let objectURL = "";

    async function loadPhoto() {
      try {
        const response = await fetch(url, { signal: controller.signal, cache: "no-store" });
        if (!response.ok) throw new Error("Foto tidak tersedia");
        const image = await response.blob();
        if (!image.type.startsWith("image/")) throw new Error("Berkas bukan gambar");
        if (controller.signal.aborted) return;
        objectURL = URL.createObjectURL(image);
        setSrc(objectURL);
      } catch {
        if (!controller.signal.aborted) setError(true);
      }
    }

    void loadPhoto();
    return () => {
      controller.abort();
      if (objectURL) URL.revokeObjectURL(objectURL);
    };
  }, [url]);

  return (
    <figure>
      {src && !error ? (
        <img src={src} alt={photo.title} className="aspect-[4/3] w-full rounded-lg border border-slate-200 bg-slate-50 object-contain" onError={() => setError(true)} />
      ) : (
        <div className="flex aspect-[4/3] items-center justify-center rounded-lg border border-slate-200 bg-slate-50 p-3 text-center text-sm text-slate-600">
          {error ? "Foto tidak dapat ditampilkan." : "Memuat foto…"}
        </div>
      )}
      <figcaption className="mt-2 break-words text-sm text-slate-700">{photo.title}</figcaption>
    </figure>
  );
}

function AssetDocuments({ asset, onSaved }: { asset: AssetDetail; onSaved: () => void }) {
  const [saving, setSaving] = useState(false);
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");

  async function upload(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = event.currentTarget;
    const fields = new FormData(form);
    const file = fields.get("file");
    setMessage("");
    setError("");
    if (!(file instanceof File) || !file.size) {
      setError("Pilih berkas yang akan diunggah.");
      return;
    }
    if (file.size > 10 * 1024 * 1024) {
      setError("Ukuran lampiran maksimal 10 MiB.");
      return;
    }

    setSaving(true);
    try {
      const result = await apiFetch<AssetDocument>(`/assets/${asset.id}/documents`, { method: "POST", body: fields });
      if (result.success) {
        form.reset();
        setMessage("Lampiran berhasil diunggah.");
        onSaved();
      } else {
        setError(result.error?.message ?? "Lampiran gagal diunggah.");
      }
    } catch {
      setError("Gagal menghubungi API.");
    } finally {
      setSaving(false);
    }
  }

  return (
    <section className={PANEL} aria-labelledby="asset-docs">
      <h3 id="asset-docs" className="text-lg font-bold">Lampiran teknis</h3>
      {asset.documents.length ? (
        <ul className="mt-2 divide-y divide-slate-200 text-sm">
          {asset.documents.map((document) => (
            <li key={document.id} className="flex flex-wrap items-center gap-x-3 gap-y-1 py-2">
              <a href={`${API_BASE_URL}/assets/${asset.id}/documents/${document.id}`} target="_blank" rel="noreferrer" className={LINK}>{document.title}</a>
              <span className="text-slate-600">{optionLabel(DOCUMENT_TYPES, document.doc_type)} · {formatWIB(document.uploaded_at)}</span>
            </li>
          ))}
        </ul>
      ) : <p className="mt-2 text-sm text-slate-600">Belum ada lampiran.</p>}
      {asset.status !== "DEACTIVATED" && (
        <form onSubmit={upload} className="mt-4 space-y-3 border-t border-slate-200 pt-4">
          <fieldset disabled={saving} className="grid min-w-0 gap-3 sm:grid-cols-2">
            <label className="text-sm font-medium">
              Judul lampiran
              <input name="title" className={CONTROL} required />
            </label>
            <label className="text-sm font-medium">
              Jenis lampiran
              <select name="doc_type" className={CONTROL} required>
                <option value="">Pilih jenis</option>
                {DOCUMENT_TYPES.map(({ value, label }) => <option key={value} value={value}>{label}</option>)}
              </select>
            </label>
            <label className="text-sm font-medium sm:col-span-2">
              Berkas PDF, JPEG, PNG, atau WebP hingga 10 MiB
              <input name="file" type="file" accept="application/pdf,image/jpeg,image/png,image/webp" className={CONTROL} required />
            </label>
          </fieldset>
          <button type="submit" className={BUTTON} disabled={saving}>{saving ? "Mengunggah…" : "Unggah lampiran"}</button>
          {message && <p role="status" className={SUCCESS}>{message}</p>}
          {error && <p role="alert" className={ERROR}>{error}</p>}
        </form>
      )}
    </section>
  );
}
