"use client";

import { useEffect, useState } from "react";
import { formatWIB } from "@/lib/api-client";
import { PhotoInput } from "./PhotoInput";
import { listBreakdownPhotos, readBreakdownPhoto, uploadBreakdownPhoto, type BreakdownPhoto } from "./breakdown-photos";

export function BreakdownPhotoPanel({ reportId, simulated, workOrderId, canAdd = true }: {
  reportId: string;
  simulated: boolean;
  workOrderId?: string;
  canAdd?: boolean;
}) {
  const [open, setOpen] = useState(false);
  const [photos, setPhotos] = useState<BreakdownPhoto[]>([]);
  const [file, setFile] = useState<File | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");
  async function refresh() {
    setLoading(true); setError("");
    try { setPhotos(await listBreakdownPhotos(reportId, simulated)); }
    catch (err) { setError(err instanceof Error ? err.message : "Foto belum dapat dimuat."); }
    finally { setLoading(false); }
  }
  useEffect(() => { if (open) void refresh(); }, [open, reportId, simulated]);

  async function save() {
    if (!file) { setError("Pilih atau ambil foto terlebih dahulu."); return; }
    setLoading(true); setError(""); setMessage("");
    try {
      const photo = await uploadBreakdownPhoto(reportId, workOrderId ? "AFTER" : "BEFORE", file, simulated, workOrderId);
      setPhotos((prev) => [...prev, photo]); setFile(null);
      setMessage(simulated ? "Foto contoh tersimpan sementara di halaman ini." : "Foto berhasil disimpan.");
    } catch (err) { setError(err instanceof Error ? err.message : "Foto belum dapat disimpan. Periksa kembali sebelum mencoba lagi."); }
    finally { setLoading(false); }
  }

  return (
    <section className="mt-3 rounded-lg border border-slate-200 bg-white p-3">
      <button type="button" aria-expanded={open} onClick={() => setOpen((value) => !value)} className="text-xs font-bold text-[#146534]">
        {open ? "▾" : "▸"} Foto sebelum &amp; sesudah
      </button>
      {open && <div className="mt-3 space-y-3">
        {simulated && <p className="text-xs text-amber-800">Mode simulasi: foto hanya tersimpan sementara di halaman ini.</p>}
        <div className="grid gap-3 sm:grid-cols-2">
          {(["BEFORE", "AFTER"] as const).map((phase) => {
            const filtered = photos.filter((photo) => photo.phase === phase && (phase === "BEFORE" || !workOrderId || photo.work_order_id === workOrderId));
            return <div key={phase}><p className="mb-1 text-xs font-bold text-slate-700">{phase === "BEFORE" ? "Sebelum perbaikan" : "Sesudah perbaikan"}</p>{filtered.length ? <div className="space-y-2">{filtered.map((photo) => <Photo key={photo.id} reportId={reportId} photo={photo} simulated={simulated} />)}</div> : <p className="text-xs text-slate-500">Belum ada foto.</p>}</div>;
          })}
        </div>
        {canAdd && <div className="space-y-2 border-t border-slate-100 pt-3"><p className="text-xs font-semibold text-slate-700">Tambah foto {workOrderId ? "sesudah perbaikan" : "sebelum perbaikan"}</p><PhotoInput value={file} onChange={setFile} disabled={loading} /><button type="button" onClick={() => void save()} disabled={loading || !file} className="rounded-lg bg-[#15803d] px-3 py-2 text-xs font-semibold text-white disabled:opacity-50">{loading ? "Menyimpan…" : "Simpan foto"}</button></div>}
        {loading && <p role="status" className="text-xs text-slate-600">Memproses foto…</p>}
        {message && <p role="status" className="text-xs text-green-700">{message}</p>}
        {error && <p role="alert" className="text-xs text-red-700">{error}</p>}
      </div>}
    </section>
  );
}

function Photo({ reportId, photo, simulated }: { reportId: string; photo: BreakdownPhoto; simulated: boolean }) {
  const [src, setSrc] = useState("");
  const [error, setError] = useState(false);
  useEffect(() => {
    const controller = new AbortController(); let url = "";
    readBreakdownPhoto(reportId, photo.id, simulated, controller.signal).then((blob) => {
      if (!controller.signal.aborted) { url = URL.createObjectURL(blob); setSrc(url); }
    }).catch(() => { if (!controller.signal.aborted) setError(true); });
    return () => { controller.abort(); if (url) URL.revokeObjectURL(url); };
  }, [reportId, photo.id, simulated]);
  return <figure>{src ? <img src={src} alt={photo.phase === "BEFORE" ? "Foto sebelum perbaikan" : "Foto sesudah perbaikan"} className="max-h-48 w-full rounded-lg border border-slate-200 object-contain" /> : <p className="text-xs text-slate-500">{error ? "Foto tidak dapat ditampilkan." : "Memuat foto…"}</p>}<figcaption className="mt-1 text-[11px] text-slate-500">{formatWIB(photo.uploaded_at)}</figcaption></figure>;
}
