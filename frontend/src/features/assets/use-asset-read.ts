"use client";

import { useEffect, useState } from "react";
import { apiFetch } from "@/lib/api-client";

export function useAssetRead<T>(url: string) {
  const [result, setResult] = useState<{ url: string; data?: T; error?: string }>();
  const [revision, setRevision] = useState(0);

  useEffect(() => {
    const controller = new AbortController();
    async function load() {
      try {
        const response = await apiFetch<T>(url, { signal: controller.signal });
        if (controller.signal.aborted) return;

        if (response.success && response.data !== undefined) {
          setResult({ url, data: response.data });
        } else {
          setResult({ url, error: response.error?.message ?? "Data gagal dimuat." });
        }
      } catch {
        if (!controller.signal.aborted) setResult({ url, error: "Gagal menghubungi API." });
      }
    }
    void load();
    return () => controller.abort();
  }, [url, revision]);

  return {
    data: result?.url === url ? result.data : undefined,
    error: result?.url === url ? result.error : undefined,
    reload: () => setRevision((value) => value + 1),
  };
}
