"use client";

import { useEffect, useState } from "react";

interface FormattedWib {
  dateLabel: string;
  timeLabel: string;
}

function formatCurrentWib(now: Date): FormattedWib {
  const dateLabel = new Intl.DateTimeFormat("id-ID", {
    timeZone: "Asia/Jakarta",
    weekday: "short",
    day: "2-digit",
    month: "short",
    year: "numeric",
  }).format(now);

  const timeLabel = new Intl.DateTimeFormat("id-ID", {
    timeZone: "Asia/Jakarta",
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
    hour12: false,
  })
    .format(now)
    .replace(/\./g, ":");

  return { dateLabel, timeLabel };
}

export function WibClock({ compact = false }: { compact?: boolean }) {
  const [formatted, setFormatted] = useState<FormattedWib | null>(null);

  useEffect(() => {
    const update = () => setFormatted(formatCurrentWib(new Date()));
    update();
    const timer = window.setInterval(update, 1000);
    return () => window.clearInterval(timer);
  }, []);

  if (compact) {
    return (
      <div
        className="font-mono-tabular text-xs text-[#475569] flex items-center justify-between gap-3"
        aria-live="off"
      >
        <span>Site Pulogadung</span>
        <span className="min-w-[11ch] text-right font-medium text-[#0f172a]">
          {formatted ? `${formatted.timeLabel} WIB` : "--:--:-- WIB"}
        </span>
      </div>
    );
  }

  return (
    <div
      className="flex flex-col items-end text-right shrink-0"
      aria-label="Waktu operasional zona WIB Asia Jakarta"
    >
      <span className="font-mono-tabular text-base font-semibold text-white tracking-tight min-w-[11ch]">
        {formatted ? `${formatted.timeLabel} WIB` : "--:--:-- WIB"}
      </span>
      <span className="text-xs text-[#b9d8c8] mt-0.5 min-h-[1rem]">
        {formatted ? formatted.dateLabel : "Zona Asia/Jakarta"}
      </span>
    </div>
  );
}
