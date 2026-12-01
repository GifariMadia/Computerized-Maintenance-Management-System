"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { apiFetch, formatWIB } from "@/lib/api-client";
import {
  BUTTON, ERROR, LINK, PANEL, SECONDARY_BUTTON, STATUSES,
  optionLabel, valueText, type AssetDetail,
} from "./asset-data";
import { useAssetRead } from "./use-asset-read";
import { AssetDetailNavigation } from "./AssetDetailNavigation";

type Work = {
  id: string;
  wo_number: string;
  wo_type: string;
  status: string;
  work_result: string | null;
  occurred_at: string;
  closed_at: string;
  verified_at: string;
  technician: string | null;
  summary: string | null;
  diagnosis: string | null;
  root_cause: string | null;
  action_taken: string | null;
  active_repair_minutes: number | null;
  waiting_minutes: number | null;
  downtime_minutes: number | null;
  downtime_type: string | null;
  breakdown_report_no: string | null;
  planned_date: string | null;
  inspection_type: string | null;
  checklist_results: unknown;
  inspection_readings: unknown;
};

type ComponentPosition = {
  id: string;
  position_code: string;
  position_name: string;
  part_code: string | null;
  interval_basis: string;
  replacement_interval: number | null;
  last_replaced_at: string | null;
  last_replaced_op_hours: number | null;
  next_target_date: string | null;
  next_target_op_hours: number | null;
};

type Replacement = {
  id: string;
  position_id: string;
  position_code: string;
  part_code: string | null;
  part_description: string | null;
  wo_number: string;
  quantity: number;
  transacted_at: string;
};

type Card = {
  asset: AssetDetail;
  history: Work[];
  components: ComponentPosition[];
  replacements: Replacement[];
  history_total: number;
  page: number;
  page_size: number;
  summary: {
    breakdown_count: number;
    preventive_count: number;
    inspection_count: number;
    corrective_count: number;
    downtime_minutes: number;
    mttr_minutes: number | null;
    mtbf_hours: number | null;
  };
};

const WORK_TYPES = [
  { value: "BREAKDOWN", label: "Breakdown" },
  { value: "PREVENTIVE", label: "Pemeliharaan preventif" },
  { value: "INSPECTION", label: "Inspeksi" },
  { value: "CORRECTIVE", label: "Pemeliharaan korektif" },
];

export function MachineCard({ id }: { id: string }) {
  const [page, setPage] = useState(1);
  const [printHistory, setPrintHistory] = useState<Work[]>();
  const [printing, setPrinting] = useState(false);
  const [printError, setPrintError] = useState("");
  const path = `/assets/${encodeURIComponent(id)}/machine-card`;
  const { data: card, error } = useAssetRead<Card>(`${path}?page=${page}&page_size=20`);

  useEffect(() => {
    if (!printHistory) return;
    window.print();
    setPrintHistory(undefined);
    setPrinting(false);
  }, [printHistory]);

  async function print() {
    if (!card) return;
    setPrintError("");
    setPrinting(true);
    try {
      // Load the complete verified history for the print view.
      const history: Work[] = [];
      for (let nextPage = 1; ; nextPage++) {
        const response = await apiFetch<Card>(`${path}?page=${nextPage}&page_size=100`);
        if (!response.success || !response.data) throw new Error("Failed to read machine card");
        const data = response.data;
        history.push(...data.history);
        if (data.page * data.page_size >= data.history_total || data.history.length === 0) break;
      }
      setPrintHistory(history);
    } catch {
      setPrintError("Riwayat lengkap gagal dimuat untuk dicetak. Coba lagi.");
      setPrinting(false);
    }
  }

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap gap-4 text-sm print:hidden">
        <Link href="/assets?view=machine-card" className={LINK}>Pilih aset</Link>
      </div>
      {error && <p className={ERROR} role="alert">{error}</p>}
      {!card && !error && <p role="status">Memuat kartu mesin…</p>}
      {card && (
        <>
          <AssetDetailNavigation id={id} active="machine-card" />
          <section className={PANEL}>
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div>
                <h2 className="text-xl font-bold">Kartu mesin</h2>
                <p className="mt-1 font-semibold">{card.asset.name} · {card.asset.asset_code}</p>
                <p className="text-sm text-slate-600">{card.asset.division_name} · {optionLabel(STATUSES, card.asset.status)}</p>
              </div>
              <button type="button" className={`${BUTTON} print:hidden`} onClick={print} disabled={printing}>
                {printing ? "Menyiapkan cetakan…" : "Cetak / Simpan PDF"}
              </button>
            </div>
            {printError && <p role="alert" className={`mt-2 print:hidden ${ERROR}`}>{printError}</p>}
            <dl className="mt-4 grid gap-3 text-sm sm:grid-cols-2 lg:grid-cols-4">
              {[
                ["Breakdown", card.summary.breakdown_count],
                ["Preventif", card.summary.preventive_count],
                ["Inspeksi", card.summary.inspection_count],
                ["Korektif", card.summary.corrective_count],
                ["Downtime (menit)", card.summary.downtime_minutes],
                ["MTTR (menit)", card.summary.mttr_minutes],
                ["MTBF (jam)", card.summary.mtbf_hours],
              ].map(([label, value]) => (
                <div key={String(label)}>
                  <dt className="text-slate-600">{label}</dt>
                  <dd className="font-semibold">{valueText(value)}</dd>
                </div>
              ))}
            </dl>
          </section>

          <section className={PANEL}>
            <h3 className="text-lg font-bold">Riwayat pekerjaan terverifikasi</h3>
            <div className={printHistory ? "print:hidden" : ""}>
              <WorkHistory items={card.history} />
            </div>
            {printHistory && <div className="hidden print:block"><WorkHistory items={printHistory} expand /></div>}
            {card.history_total > card.page_size && (
              <div className="mt-4 flex flex-wrap items-center gap-2 print:hidden">
                <button type="button" className={SECONDARY_BUTTON} disabled={page === 1} onClick={() => setPage(page - 1)}>Sebelumnya</button>
                <p className="text-sm">Halaman {card.page} dari {Math.ceil(card.history_total / card.page_size)}</p>
                <button type="button" className={SECONDARY_BUTTON} disabled={card.page * card.page_size >= card.history_total} onClick={() => setPage(page + 1)}>Berikutnya</button>
              </div>
            )}
          </section>

          <section className={PANEL}>
            <h3 className="text-lg font-bold">Posisi komponen</h3>
            {card.components.length ? (
              <ul className="mt-2 divide-y divide-slate-200 text-sm">
                {card.components.map((component) => (
                  <li key={component.id} className="space-y-1 py-3 break-inside-avoid">
                    <h4 className="font-semibold">{component.position_code} · {component.position_name}</h4>
                    <p>Part {valueText(component.part_code)} · Interval {valueText(component.replacement_interval)} ({component.interval_basis})</p>
                    <p>Penggantian terakhir {valueText(component.last_replaced_at?.slice(0, 10))} · Jam operasi {valueText(component.last_replaced_op_hours)}</p>
                    <p>Target berikutnya {valueText(component.next_target_date?.slice(0, 10))} · Jam operasi {valueText(component.next_target_op_hours)}</p>
                  </li>
                ))}
              </ul>
            ) : <p className="mt-2 text-sm text-slate-600">Belum ada posisi komponen.</p>}
          </section>

          <section className={PANEL}>
            <h3 className="text-lg font-bold">Riwayat penggantian komponen</h3>
            {card.replacements.length ? (
              <ul className="mt-2 divide-y divide-slate-200 text-sm">
                {card.replacements.map((item) => (
                  <li key={item.id} className="space-y-1 py-3 break-inside-avoid">
                    <h4 className="font-semibold">{item.position_code} · {valueText(item.part_code)}</h4>
                    <p>{item.wo_number} · {formatWIB(item.transacted_at)} · Jumlah {item.quantity}</p>
                    {item.part_description && <p>{item.part_description}</p>}
                  </li>
                ))}
              </ul>
            ) : <p className="mt-2 text-sm text-slate-600">Belum ada penggantian komponen.</p>}
          </section>
        </>
      )}
    </div>
  );
}

function WorkHistory({ items, expand }: { items: Work[]; expand?: boolean }) {
  if (!items.length) return <p className="mt-2 text-sm text-slate-600">Belum ada riwayat pekerjaan terverifikasi.</p>;
  return (
    <ol className="mt-2 divide-y divide-slate-200 text-sm">
      {items.map((work) => (
        <li key={work.id} className="space-y-2 py-3 break-inside-avoid">
          <h4 className="font-semibold">{work.wo_number} · {optionLabel(WORK_TYPES, work.wo_type)}</h4>
          <p className="text-slate-600">{formatWIB(work.occurred_at)} · Diverifikasi {formatWIB(work.verified_at)}</p>
          <p>{work.summary || work.work_result || "Belum ada ringkasan pekerjaan."}</p>
          <details open={expand}>
            <summary className="cursor-pointer print:hidden">Rincian pekerjaan</summary>
            <dl className="mt-2 grid gap-2 sm:grid-cols-2">
              {[
                ["Teknisi", work.technician], ["Hasil pekerjaan", work.work_result],
                ["Closed", work.closed_at && formatWIB(work.closed_at)],
                ["Laporan breakdown", work.breakdown_report_no], ["Diagnosis", work.diagnosis],
                ["Akar masalah", work.root_cause], ["Tindakan", work.action_taken],
                ["Waktu perbaikan aktif (menit)", work.active_repair_minutes], ["Waktu tunggu (menit)", work.waiting_minutes],
                ["Downtime (menit)", work.downtime_minutes], ["Jenis downtime", work.downtime_type],
                ["Jadwal PM", work.planned_date?.slice(0, 10)], ["Jenis inspeksi", work.inspection_type],
                ["Hasil checklist", work.checklist_results], ["Pembacaan inspeksi", work.inspection_readings],
              ].filter(([, value]) => value != null && value !== "").map(([label, value]) => (
                <div key={String(label)} className="min-w-0">
                  <dt className="text-slate-600">{String(label)}</dt>
                  <dd className="break-words">{valueText(value)}</dd>
                </div>
              ))}
            </dl>
          </details>
        </li>
      ))}
    </ol>
  );
}
