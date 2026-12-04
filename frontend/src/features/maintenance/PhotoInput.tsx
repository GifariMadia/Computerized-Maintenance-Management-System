"use client";

import { useEffect, useRef, useState } from "react";

const MAX_PHOTO_BYTES = 5 * 1024 * 1024;

export function PhotoInput({ value, onChange, disabled = false }: {
  value: File | null;
  onChange: (file: File | null) => void;
  disabled?: boolean;
}) {
  const videoRef = useRef<HTMLVideoElement>(null);
  const streamRef = useRef<MediaStream | null>(null);
  const cameraRequest = useRef(0);
  const [cameraOpen, setCameraOpen] = useState(false);
  const [preview, setPreview] = useState("");
  const [error, setError] = useState("");

  function stopCamera() {
    cameraRequest.current += 1;
    streamRef.current?.getTracks().forEach((track) => track.stop());
    streamRef.current = null;
    setCameraOpen(false);
  }

  useEffect(() => () => { cameraRequest.current += 1; streamRef.current?.getTracks().forEach((track) => track.stop()); }, []);
  useEffect(() => {
    if (!value) { setPreview(""); return; }
    const url = URL.createObjectURL(value);
    setPreview(url);
    return () => URL.revokeObjectURL(url);
  }, [value]);
  useEffect(() => {
    if (cameraOpen && videoRef.current && streamRef.current) videoRef.current.srcObject = streamRef.current;
  }, [cameraOpen]);

  function choose(file: File | undefined) {
    if (!file) return;
    if (!["image/jpeg", "image/png", "image/webp"].includes(file.type)) {
      setError("Gunakan foto JPEG, PNG, atau WebP."); return;
    }
    if (!file.size || file.size > MAX_PHOTO_BYTES) {
      setError("Ukuran foto maksimal 5 MB."); return;
    }
    setError(""); onChange(file); stopCamera();
  }

  async function openCamera() {
    setError("");
    if (!navigator.mediaDevices?.getUserMedia) {
      setError("Kamera tidak tersedia di browser ini. Pilih foto dari perangkat."); return;
    }
    const request = ++cameraRequest.current;
    try {
      const stream = await navigator.mediaDevices.getUserMedia({ video: { facingMode: { ideal: "environment" } }, audio: false });
      if (request !== cameraRequest.current) { stream.getTracks().forEach((track) => track.stop()); return; }
      streamRef.current = stream;
      setCameraOpen(true);
    } catch {
      if (request === cameraRequest.current) setError("Kamera tidak dapat dibuka. Periksa izin kamera atau pilih foto dari perangkat.");
    }
  }

  function capturePhoto() {
    const video = videoRef.current;
    if (!video?.videoWidth || !video.videoHeight) { setError("Kamera belum siap. Coba lagi."); return; }
    const scale = Math.min(1, 1600 / Math.max(video.videoWidth, video.videoHeight));
    const canvas = document.createElement("canvas");
    canvas.width = Math.round(video.videoWidth * scale);
    canvas.height = Math.round(video.videoHeight * scale);
    const context = canvas.getContext("2d");
    if (!context) { setError("Foto tidak dapat diambil. Coba pilih foto dari perangkat."); return; }
    context.drawImage(video, 0, 0, canvas.width, canvas.height);
    canvas.toBlob((blob) => {
      if (blob) choose(new File([blob], `foto-${Date.now()}.jpg`, { type: "image/jpeg" }));
      else setError("Foto tidak dapat diambil. Coba lagi.");
    }, "image/jpeg", 0.88);
  }

  return (
    <div className="space-y-2 rounded-lg border border-slate-200 bg-slate-50 p-3">
      <div className="flex flex-wrap items-center gap-2">
        {!cameraOpen && <button type="button" disabled={disabled} onClick={() => void openCamera()} className="rounded-lg bg-[#153c26] px-3 py-2 text-xs font-semibold text-white disabled:opacity-50">📷 Buka kamera</button>}
        <label className="cursor-pointer rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs font-semibold text-slate-700">
          Pilih foto
          <input type="file" accept="image/jpeg,image/png,image/webp" disabled={disabled} className="sr-only" onChange={(e) => { choose(e.target.files?.[0]); e.target.value = ""; }} />
        </label>
        {value && <button type="button" disabled={disabled} onClick={() => onChange(null)} className="text-xs font-semibold text-red-700">Hapus foto terpilih</button>}
      </div>
      {cameraOpen && <div className="space-y-2"><video ref={videoRef} autoPlay playsInline muted className="max-h-64 w-full rounded-lg bg-slate-900 object-contain" aria-label="Pratinjau kamera" /><div className="flex gap-2"><button type="button" onClick={capturePhoto} className="rounded-lg bg-[#15803d] px-3 py-2 text-xs font-semibold text-white">Ambil foto</button><button type="button" onClick={stopCamera} className="rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs">Tutup kamera</button></div></div>}
      {preview && <img src={preview} alt="Pratinjau foto yang dipilih" className="max-h-48 rounded-lg border border-slate-200 object-contain" />}
      <p className="text-[11px] text-slate-600">JPEG, PNG, atau WebP, maksimal 5 MB. Kamera memerlukan izin browser.</p>
      {error && <p role="alert" className="text-xs text-red-700">{error}</p>}
    </div>
  );
}
