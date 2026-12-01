"use client";

import { useState, type FormEvent } from "react";
import { apiFetch, formatWIB } from "@/lib/api-client";
import {
  BUTTON, CONTROL, ERROR, PANEL, SECONDARY_BUTTON, SUCCESS,
  optionLabel, valueText, type AssetDetail,
} from "./asset-data";
import { useAssetRead } from "./use-asset-read";

type ChangeRequest = {
  id: string;
  request_type: string;
  proposed_changes: Record<string, unknown>;
  effective_date: string | null;
  reason: string;
  status: string;
  requested_at: string;
  reviewed_at: string | null;
  review_notes: string | null;
  applied_at: string | null;
};
type ActionResult = { id: string; version: number; status: string; request_status?: string; applied_at?: string };
type Decision = "APPROVED" | "REJECTED" | "APPLIED";

const REQUEST_STATUSES = [
  { value: "PENDING", label: "Menunggu persetujuan" },
  { value: "APPROVED", label: "Disetujui" },
  { value: "REJECTED", label: "Ditolak" },
  { value: "APPLIED", label: "Sudah diterapkan" },
];

export function AssetWorkflow({ asset, onChanged, section }: { asset: AssetDetail; onChanged: () => void; section: "approvals" | "deactivation" }) {
  const url = `/assets/${asset.id}`;
  const { data, error: listError, reload } = useAssetRead<{ items: ChangeRequest[] }>(`${url}/change-requests`);
  const [saving, setSaving] = useState(false);
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");

  async function send(path: string, body: unknown, onSuccess: (result: ActionResult) => string) {
    setSaving(true);
    setMessage("");
    setError("");
    try {
      const result = await apiFetch<ActionResult>(path, { method: "POST", body: JSON.stringify(body) });
      if (result.success && result.data) {
        setMessage(onSuccess(result.data));
        reload();
        onChanged();
      } else {
        setError(result.error?.message ?? "Aksi gagal disimpan.");
      }
    } catch {
      setError("Gagal menghubungi API.");
    } finally {
      setSaving(false);
    }
  }

  function deactivate(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = event.currentTarget;
    const fields = new FormData(form);
    if (!window.confirm(`Ajukan penonaktifan aset ${asset.asset_code}?`)) return;
    void send(`${url}/deactivate`, {
      version: asset.version,
      reason: fields.get("reason"),
      effective_date: fields.get("effective_date"),
    }, (result) => {
      form.reset();
      if (result.status === "DEACTIVATED") return "Aset berhasil dinonaktifkan.";
      return result.request_status === "PENDING" ? "Penonaktifan diajukan untuk persetujuan." : "Penonaktifan dijadwalkan.";
    });
  }

  function review(event: FormEvent<HTMLFormElement>, id: string) {
    event.preventDefault();
    const form = event.currentTarget;
    const fields = new FormData(form);
    const button = (event.nativeEvent as SubmitEvent).submitter;
    if (!(button instanceof HTMLButtonElement)) return;
    const decision = button.value as Decision;
    if (!window.confirm(`${button.textContent} permintaan ini?`)) return;
    void send(`${url}/change-requests/${id}/review`, { decision, notes: fields.get("notes") }, (result) => {
      form.reset();
      if (decision === "REJECTED") return "Permintaan ditolak.";
      return result.applied_at || result.request_status === "APPLIED"
        ? "Permintaan sudah diterapkan."
        : "Permintaan disetujui.";
    });
  }

  return (
    <>
      {section === "deactivation" && asset.status !== "DEACTIVATED" && (
        <section className={PANEL} id="deactivate-asset">
          <h2 className="text-lg font-semibold text-red-800">Nonaktifkan aset</h2>
          <p className="mt-2 text-sm text-slate-600">Isi alasan dan tanggal efektif. Sistem memeriksa WO terbuka dan jadwal PM aktif.</p>
          <form onSubmit={deactivate} className="mt-3 space-y-3">
            <fieldset disabled={saving} className="grid min-w-0 gap-3 sm:grid-cols-2">
              <label className="text-sm font-medium">
                Alasan penonaktifan
                <textarea name="reason" className={CONTROL} rows={2} required />
              </label>
              <label className="text-sm font-medium">
                Tanggal efektif
                <input name="effective_date" type="date" className={CONTROL} required />
              </label>
            </fieldset>
            <button type="submit" className={BUTTON} disabled={saving}>Ajukan penonaktifan</button>
          </form>
          {message && <p role="status" className={`mt-2 ${SUCCESS}`}>{message}</p>}
          {error && <p role="alert" className={`mt-2 ${ERROR}`}>{error}</p>}
        </section>
      )}

      {section === "deactivation" && asset.status === "DEACTIVATED" && (
        <p className={PANEL}>Aset ini sudah nonaktif.</p>
      )}

      {section === "approvals" && (
      <section id="approval-requests" className={PANEL} aria-labelledby="approval-requests-heading">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h3 id="approval-requests-heading" className="text-lg font-bold">Permintaan perubahan dan penonaktifan</h3>
          <button type="button" className={SECONDARY_BUTTON} onClick={reload}>Muat ulang permintaan</button>
        </div>
        {message && <p role="status" className={`mt-2 ${SUCCESS}`}>{message}</p>}
        {error && <p role="alert" className={`mt-2 ${ERROR}`}>{error}</p>}
        {listError && <p role="alert" className={`mt-2 ${ERROR}`}>{listError}</p>}
        {!data && !listError && <p className="mt-2 text-sm" role="status">Memuat permintaan…</p>}
        {data?.items.length === 0 && <p className="mt-2 text-sm text-slate-600">Belum ada permintaan untuk aset ini.</p>}
        {data?.items.map((request) => (
          <article key={request.id} className="mt-3 space-y-2 rounded-lg border border-slate-200 p-3 text-sm">
            <h4 className="font-semibold">{request.request_type === "DEACTIVATION" ? "Penonaktifan aset" : "Perubahan data"} · {optionLabel(REQUEST_STATUSES, request.status)}</h4>
            <p>{request.reason}</p>
            <p className="text-slate-600">Diajukan {formatWIB(request.requested_at)}{request.effective_date && ` · Efektif ${request.effective_date.slice(0, 10)}`}</p>
            {request.applied_at && <p>Diterapkan {formatWIB(request.applied_at)}</p>}
            {request.review_notes && <p>Catatan persetujuan {request.review_notes}</p>}
            {Object.keys(request.proposed_changes ?? {}).length > 0 && (
              <details>
                <summary className="cursor-pointer">Rincian usulan</summary>
                <dl className="mt-1 space-y-1">
                  {Object.entries(request.proposed_changes).map(([key, value]) => (
                    <div key={key} className="grid gap-1 sm:grid-cols-2">
                      <dt className="break-words font-medium">{key}</dt>
                      <dd className="break-words">{valueText(value)}</dd>
                    </div>
                  ))}
                </dl>
              </details>
            )}
            {(request.status === "PENDING" || (request.status === "APPROVED" && request.effective_date && !request.applied_at)) && (
              <form className="space-y-2" onSubmit={(event) => review(event, request.id)}>
                <label className="block">
                  Catatan peninjau
                  <input name="notes" className={CONTROL} disabled={saving} />
                </label>
                <div className="flex flex-wrap gap-2">
                  {request.status === "PENDING" ? (
                    <>
                      <button type="submit" className={BUTTON} value="APPROVED" disabled={saving}>Setujui</button>
                      <button type="submit" className={SECONDARY_BUTTON} value="REJECTED" disabled={saving}>Tolak</button>
                    </>
                  ) : <button type="submit" className={BUTTON} value="APPLIED" disabled={saving}>Terapkan</button>}
                </div>
              </form>
            )}
          </article>
        ))}
      </section>
      )}
    </>
  );
}
