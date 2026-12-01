"use client";

import Link from "next/link";
import { useRef, useState, type FormEvent } from "react";
import { apiFetch } from "@/lib/api-client";
import type { ApiEnvelope } from "@/lib/types";
import {
  BUTTON, CONTROL, CRITICALITIES, ERROR, LINK, PANEL, SECONDARY_BUTTON, STATUSES, SUCCESS,
  type Area, type AssetDetail, type Division,
} from "./asset-data";
import { useAssetRead } from "./use-asset-read";

type SavedAsset = { id: string; asset_code?: string; request_status?: string };
type SpecRow = { id: number; label: string; value: string; original?: unknown };

const REQUIRED_FIELDS = [
  { name: "asset_code", label: "Kode aset (Asset ID)", example: "TEST-M2-001" },
  { name: "name", label: "Nama aset", example: "Motor uji" },
  { name: "asset_type", label: "Jenis aset", example: "UTILITY_SYSTEM" },
  { name: "category", label: "Kategori", example: "Motor" },
] as const;

const OPTIONAL_FIELDS = [
  { name: "location_detail", label: "Lokasi rinci" },
  { name: "line_name", label: "Lini" },
  { name: "manufacturer", label: "Pabrikan" },
  { name: "model", label: "Model" },
  { name: "serial_number", label: "Nomor seri" },
] as const;

const EDITABLE_STATUSES = STATUSES.filter(({ value }) => value !== "DEACTIVATED");

function displaySpec(value: unknown): string {
  return typeof value === "string" ? value : JSON.stringify(value);
}

export function AssetRegistrationForm({ asset, onSaved }: { asset?: AssetDetail; onSaved?: (requestPending: boolean) => void }) {
  const { data: divisions, error: divisionError } = useAssetRead<Division[]>("/core/divisions");
  const { data: refs, error: refsError } = useAssetRead<{ areas: Area[] }>("/assets/references");
  const [isSaving, setIsSaving] = useState(false);
  const [saved, setSaved] = useState<SavedAsset>();
  const [error, setError] = useState<ApiEnvelope<SavedAsset>["error"]>();
  const [specRows, setSpecRows] = useState<SpecRow[]>(() =>
    Object.entries(asset?.technical_specs ?? {}).map(([label, value], id) => ({
      id, label, value: displaySpec(value), original: value,
    }))
  );
  const nextSpecId = useRef(specRows.length);

  function updateSpec(id: number, key: "label" | "value", value: string) {
    setSpecRows((rows) => rows.map((row) => row.id === id ? { ...row, [key]: value } : row));
  }

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = event.currentTarget;
    const formValues = new FormData(form);
    const fields: Record<string, unknown> = Object.fromEntries(formValues);
    setSaved(undefined);
    setError(undefined);

    const entries = specRows.map(({ label, value, original }) => [
      label.trim(),
      original !== undefined && value === displaySpec(original) ? original : value.trim(),
    ] as const);
    if (new Set(entries.map(([key]) => key)).size !== entries.length || entries.some(([key, value]) => !key || value === "")) {
      setError({ code: "INVALID_SPECS", message: "Isi nama dan nilai setiap spesifikasi. Gunakan nama yang berbeda." });
      return;
    }

    fields.technical_specs = Object.fromEntries(entries);
    fields.is_gxp_relevant = formValues.has("is_gxp_relevant");
    for (const name of ["manufacture_year", "operating_hours"]) {
      if (formValues.get(name) === "" && !asset) {
        delete fields[name];
      } else {
        fields[name] = Number(formValues.get(name));
      }
    }

    if (asset) {
      const originals: Record<string, unknown> = { ...asset, installation_date: asset.installation_date?.slice(0, 10) };
      for (const [name, value] of Object.entries(fields)) {
        const original = originals[name];
        if ((original == null && (value === "" || value === 0)) || JSON.stringify(original) === JSON.stringify(value)) {
          delete fields[name];
        }
      }
      if (Object.keys(fields).every((name) => name === "reason")) {
        setError({ code: "NO_CHANGES", message: "Ubah setidaknya satu isian aset untuk menyimpan." });
        return;
      }
      fields.version = asset.version;
    } else {
      // Keep the existing create contract for empty optional fields.
      for (const [name, value] of Object.entries(fields)) {
        if (value === "" && !REQUIRED_FIELDS.some((field) => field.name === name)) delete fields[name];
      }
    }

    setIsSaving(true);
    try {
      const result = await apiFetch<SavedAsset>(asset ? `/assets/${asset.id}` : "/assets", {
        method: asset ? "PATCH" : "POST",
        body: JSON.stringify(fields),
      });
      if (result.success && result.data) {
        if (asset) {
          onSaved?.(result.data.request_status === "PENDING");
        } else {
          setSaved(result.data);
          form.reset();
          setSpecRows([]);
        }
      } else {
        setError(result.error ?? { code: "SAVE_FAILED", message: "Aset gagal disimpan." });
      }
    } catch {
      setError({ code: "SAVE_FAILED", message: "Gagal menghubungi API. Coba lagi." });
    } finally {
      setIsSaving(false);
    }
  }

  function fieldErrorAttributes(name: string) {
    return error?.fields?.[name] ? { "aria-invalid": true, "aria-describedby": `${name}-error` } : {};
  }

  function fieldError(name: string) {
    const message = error?.fields?.[name];
    return message && <p id={`${name}-error`} className="text-sm text-red-800">{message}</p>;
  }

  return (
    <section className={asset ? "mt-4" : PANEL} aria-label={asset ? "Ubah data aset" : "Pendaftaran aset"}>
      {!asset && <h3 className="text-lg font-bold">Pendaftaran aset</h3>}
      <p className="mt-1 text-sm text-slate-600">
        {asset ? "Perubahan dapat memerlukan persetujuan sesuai peran dan jenis data." : "Isi identitas aset. Detail mesin dan spesifikasi dapat dilengkapi sesuai kebutuhan."}
      </p>

      <form onSubmit={handleSubmit} className="mt-4 space-y-4">
        <fieldset aria-label="Identitas aset" disabled={isSaving} className="grid min-w-0 gap-4 sm:grid-cols-2">
          {REQUIRED_FIELDS.map(({ name, label, example }) => (
            <div key={name} className="space-y-1">
              <label htmlFor={name} className="block text-sm font-medium">{label}</label>
              <input id={name} name={name} className={CONTROL} placeholder={example} defaultValue={asset?.[name]} required {...fieldErrorAttributes(name)} />
              {fieldError(name)}
            </div>
          ))}
          <div className="space-y-1">
            <label htmlFor="qr_code_value" className="block text-sm font-medium">Nilai QR/barcode (opsional)</label>
            <input id="qr_code_value" name="qr_code_value" className={CONTROL} placeholder="QR-TEST-M2-001" defaultValue={asset?.qr_code_value ?? ""} {...fieldErrorAttributes("qr_code_value")} />
            {fieldError("qr_code_value")}
          </div>
          <div className="space-y-1">
            <label htmlFor="division_code" className="block text-sm font-medium">Divisi</label>
            {divisions?.length ? (
              <select id="division_code" name="division_code" className={CONTROL} defaultValue={asset?.division_code ?? ""} required {...fieldErrorAttributes("division_code")}>
                <option value="" disabled>Pilih divisi</option>
                {divisions.map(({ code, name }) => <option key={code} value={code}>{name}</option>)}
              </select>
            ) : (
              <select id="division_code" className={CONTROL} disabled>
                <option>{divisionError ? "Gagal memuat divisi" : divisions ? "Divisi belum tersedia" : "Memuat divisi…"}</option>
              </select>
            )}
            {fieldError("division_code")}
          </div>
          <div className="space-y-1">
            <label htmlFor="criticality" className="block text-sm font-medium">Tingkat kekritisan</label>
            <select id="criticality" name="criticality" className={CONTROL} defaultValue={asset?.criticality ?? ""} required {...fieldErrorAttributes("criticality")}>
              <option value="" disabled>Pilih tingkat kekritisan</option>
              {CRITICALITIES.map(({ value, label }) => <option key={value} value={value}>{label}</option>)}
            </select>
            {fieldError("criticality")}
          </div>
        </fieldset>

        <details className="rounded-lg border border-slate-200 p-4">
          <summary className="cursor-pointer font-semibold">Detail mesin dan spesifikasi</summary>
          <fieldset disabled={isSaving} className="mt-4 grid min-w-0 gap-4 sm:grid-cols-2">
            <label className="text-sm font-medium">
              Area
              {refs ? (
                <select name="area_id" className={CONTROL} defaultValue={asset?.area_id ?? ""} {...fieldErrorAttributes("area_id")}>
                  <option value="">Tanpa area</option>
                  {refs.areas.map(({ id, name }) => <option key={id} value={id}>{name}</option>)}
                </select>
              ) : (
                <select className={CONTROL} disabled><option>{refsError ? "Gagal memuat area" : "Memuat area…"}</option></select>
              )}
              {fieldError("area_id")}
            </label>
            {OPTIONAL_FIELDS.map(({ name, label }) => (
              <label key={name} className="text-sm font-medium">
                {label}
                <input name={name} className={CONTROL} defaultValue={asset?.[name] ?? ""} {...fieldErrorAttributes(name)} />
                {fieldError(name)}
              </label>
            ))}
            <label className="text-sm font-medium">
              Tahun pembuatan
              <input name="manufacture_year" type="number" min="1" max="9999" className={CONTROL} defaultValue={asset?.manufacture_year ?? ""} {...fieldErrorAttributes("manufacture_year")} />
              {fieldError("manufacture_year")}
            </label>
            <label className="text-sm font-medium">
              Tanggal pemasangan
              <input name="installation_date" type="date" className={CONTROL} defaultValue={asset?.installation_date?.slice(0, 10) ?? ""} {...fieldErrorAttributes("installation_date")} />
              {fieldError("installation_date")}
            </label>
            <label className="text-sm font-medium">
              Jam operasi
              <input name="operating_hours" type="number" min="0" max="9999999999.99" step="0.01" className={CONTROL} defaultValue={asset?.operating_hours ?? ""} {...fieldErrorAttributes("operating_hours")} />
              {fieldError("operating_hours")}
            </label>
            <label className="text-sm font-medium">
              Status
              <select name="status" className={CONTROL} defaultValue={asset?.status ?? "ACTIVE"} {...fieldErrorAttributes("status")}>
                {EDITABLE_STATUSES.map(({ value, label }) => <option key={value} value={value}>{label}</option>)}
              </select>
              {fieldError("status")}
            </label>
            <label className="flex items-center gap-2 text-sm font-medium">
              <input name="is_gxp_relevant" type="checkbox" defaultChecked={asset?.is_gxp_relevant} />
              Aset terkait GxP
            </label>
          </fieldset>
          <fieldset disabled={isSaving} className="mt-5 space-y-3">
            <legend className="text-sm font-semibold">Parameter teknis</legend>
            {specRows.map(({ id, label, value }) => (
              <div key={id} className="grid items-end gap-2 sm:grid-cols-[1fr_1fr_auto]">
                <label className="text-sm font-medium">
                  Nama parameter
                  <input className={CONTROL} value={label} placeholder="Tegangan" onChange={(event) => updateSpec(id, "label", event.target.value)} />
                </label>
                <label className="text-sm font-medium">
                  Nilai
                  <input className={CONTROL} value={value} placeholder="380 V" onChange={(event) => updateSpec(id, "value", event.target.value)} />
                </label>
                <button type="button" className={SECONDARY_BUTTON} aria-label={`Hapus parameter ${label || id + 1}`} onClick={() => setSpecRows((rows) => rows.filter((row) => row.id !== id))}>Hapus</button>
              </div>
            ))}
            <button type="button" className={SECONDARY_BUTTON} onClick={() => {
              const id = nextSpecId.current++;
              setSpecRows((rows) => [...rows, { id, label: "", value: "" }]);
            }}>
              Tambah parameter
            </button>
            {fieldError("technical_specs")}
          </fieldset>
        </details>

        {asset && (
          <label className="block text-sm font-medium">
            Alasan perubahan
            <textarea name="reason" rows={2} required className={CONTROL} disabled={isSaving} {...fieldErrorAttributes("reason")} />
            {fieldError("reason")}
          </label>
        )}
        <button type="submit" className={BUTTON} disabled={isSaving || !divisions?.length}>
          {isSaving ? "Menyimpan…" : asset ? "Simpan perubahan" : "Simpan aset"}
        </button>

        {saved && (
          <div role="status" className={SUCCESS}>
            Aset {saved.asset_code} berhasil disimpan.
            <Link href={`/assets/${saved.id}`} className={`mt-1 block ${LINK}`}>Buka spesifikasi dan tambahkan lampiran</Link>
          </div>
        )}
        {error && <p role="alert" className={ERROR}>{error.message}</p>}
      </form>
    </section>
  );
}
