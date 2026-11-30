"use client";

import { useEffect, useRef, useState } from "react";
import jsQR from "jsqr";
import { ERROR, SECONDARY_BUTTON } from "./asset-data";

export function AssetQRCamera({ onScan, onClose }: { onScan: (value: string) => void; onClose: () => void }) {
  const videoRef = useRef<HTMLVideoElement>(null);
  const onScanRef = useRef(onScan);
  const [error, setError] = useState("");

  useEffect(() => {
    onScanRef.current = onScan;
  }, [onScan]);

  useEffect(() => {
    let stopped = false;
    let stream: MediaStream | undefined;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const video = videoRef.current;
    const canvas = document.createElement("canvas");
    const context = canvas.getContext("2d", { willReadFrequently: true });

    function stop() {
      stopped = true;
      if (timer) clearTimeout(timer);
      stream?.getTracks().forEach((track) => track.stop());
      if (video) video.srcObject = null;
    }

    async function start() {
      if (!window.isSecureContext || !navigator.mediaDevices?.getUserMedia) {
        setError("Kamera memerlukan akses melalui HTTPS atau localhost pada perangkat ini.");
        return;
      }
      if (!video || !context) {
        setError("Pemindai kamera tidak tersedia di browser ini.");
        return;
      }

      try {
        const camera = await navigator.mediaDevices.getUserMedia({
          audio: false,
          video: { facingMode: { ideal: "environment" } },
        });
        if (stopped) {
          camera.getTracks().forEach((track) => track.stop());
          return;
        }
        stream = camera;
        video.srcObject = camera;
        await video.play();
        if (stopped) return;

        function scan() {
          if (stopped || !video || !context) return;
          if (video.readyState >= HTMLMediaElement.HAVE_CURRENT_DATA && video.videoWidth && video.videoHeight) {
            const scale = Math.min(1, 960 / Math.max(video.videoWidth, video.videoHeight));
            canvas.width = Math.round(video.videoWidth * scale);
            canvas.height = Math.round(video.videoHeight * scale);
            context.drawImage(video, 0, 0, canvas.width, canvas.height);
            const frame = context.getImageData(0, 0, canvas.width, canvas.height);
            const result = jsQR(frame.data, frame.width, frame.height);
            if (result?.data.trim()) {
              stop();
              onScanRef.current(result.data.trim());
              return;
            }
          }
          timer = setTimeout(scan, 200);
        }
        scan();
      } catch (cause) {
        if (stopped) return;
        stop();
        const denied = cause instanceof DOMException && cause.name === "NotAllowedError";
        setError(denied
          ? "Izin kamera ditolak. Izinkan kamera di pengaturan browser lalu coba lagi."
          : "Kamera tidak dapat dibuka. Periksa kamera dan coba lagi.");
      }
    }

    void start();
    return stop;
  }, []);

  return (
    <section className="mt-3 space-y-3" aria-label="Pemindai QR dengan kamera">
      <p className="text-sm text-slate-700">Arahkan kamera ke kode QR aset.</p>
      <video ref={videoRef} autoPlay muted playsInline className="max-h-80 w-full max-w-lg rounded-lg bg-slate-900" aria-label="Tampilan kamera untuk memindai QR" />
      {error && <p role="alert" className={ERROR}>{error}</p>}
      <button type="button" className={SECONDARY_BUTTON} onClick={onClose}>Tutup kamera</button>
    </section>
  );
}
