import { API_BASE_URL, apiFetchWithStatus } from "@/lib/api-client";

export interface BreakdownPhoto {
  id: string;
  phase: "BEFORE" | "AFTER";
  work_order_id?: string | null;
  mime_type: string;
  size_bytes: number;
  uploaded_at: string;
}

const examplePhotos = new Map<string, Array<{ photo: BreakdownPhoto; file: File }>>();
const photoPath = (reportId: string) => `/breakdowns/${encodeURIComponent(reportId)}/photos`;
const newKey = () => globalThis.crypto?.randomUUID?.() ?? `${Date.now()}-${Math.random().toString(36).slice(2)}`;

export function resetExamplePhotos() { examplePhotos.clear(); }

export async function listBreakdownPhotos(reportId: string, simulated: boolean): Promise<BreakdownPhoto[]> {
  if (simulated) return (examplePhotos.get(reportId) ?? []).map((item) => item.photo);
  const { envelope } = await apiFetchWithStatus<{items: BreakdownPhoto[]}>(photoPath(reportId));
  if (!envelope.success || !envelope.data) throw new Error(envelope.error?.message ?? "Foto belum dapat dimuat.");
  return envelope.data.items;
}

export async function uploadBreakdownPhoto(reportId: string, phase: "BEFORE" | "AFTER", file: File, simulated: boolean, workOrderId?: string): Promise<BreakdownPhoto> {
  if (simulated) {
    const photo: BreakdownPhoto = { id: `photo-${newKey()}`, phase, work_order_id: workOrderId, mime_type: file.type, size_bytes: file.size, uploaded_at: new Date().toISOString() };
    examplePhotos.set(reportId, [...(examplePhotos.get(reportId) ?? []), { photo, file }]);
    return photo;
  }
  const body = new FormData();
  body.set("file", file);
  body.set("phase", phase);
  if (workOrderId) body.set("work_order_id", workOrderId);
  const { envelope } = await apiFetchWithStatus<BreakdownPhoto>(photoPath(reportId), { method: "POST", body, idempotencyKey: newKey() });
  if (!envelope.success || !envelope.data) throw new Error(envelope.error?.message ?? "Foto belum dapat disimpan.");
  return envelope.data;
}

export async function readBreakdownPhoto(reportId: string, photoId: string, simulated: boolean, signal: AbortSignal): Promise<Blob> {
  if (simulated) {
    const photo = examplePhotos.get(reportId)?.find((item) => item.photo.id === photoId);
    if (!photo) throw new Error("Foto contoh tidak ditemukan.");
    return photo.file;
  }
  const response = await fetch(`${API_BASE_URL}${photoPath(reportId)}/${encodeURIComponent(photoId)}`, { credentials: "include", cache: "no-store", signal });
  if (!response.ok) throw new Error("Foto belum dapat ditampilkan.");
  const blob = await response.blob();
  if (!blob.type.startsWith("image/")) throw new Error("Berkas bukan foto.");
  return blob;
}
