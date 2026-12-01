import type { Metadata } from "next";
import { Suspense } from "react";
import { LoginForm } from "@/features/core/LoginForm";
import { WibClock } from "@/features/core/WibClock";

export const metadata: Metadata = {
  title: "Masuk",
  description:
    "Portal autentikasi CMMS Department Engineering PT Bintang Toedjoe Site Pulogadung untuk Divisi Maintenance, Utility, Building Maintenance, dan Spare Part.",
};

const ENGINEERING_DIVISIONS = [
  {
    code: "01",
    name: "Maintenance",
    scope: "Pemeliharaan, perbaikan, dan pemeriksaan mesin serta peralatan produksi.",
  },
  {
    code: "02",
    name: "Utility",
    scope: "Pengelolaan peralatan serta sistem penunjang operasional pabrik.",
  },
  {
    code: "03",
    name: "Building Maintenance",
    scope: "Pemeliharaan dan inspeksi fasilitas serta sarana bangunan site.",
  },
  {
    code: "04",
    name: "Spare Part",
    scope: "Kontrol kebutuhan material, persediaan, dan rekonsiliasi pemakaian suku cadang.",
  },
];

function LoginFormFallback() {
  return (
    <div
      className="w-full max-w-[440px] mx-auto bg-white rounded-2xl border-0 lg:border lg:border-[#d5ddd9] shadow-[0_16px_40px_rgba(8,28,18,0.18)] lg:shadow-[0_12px_32px_rgba(8,28,18,0.08),0_1px_3px_rgba(8,28,18,0.05)] overflow-hidden"
      aria-busy="true"
      aria-label="Memuat formulir login"
    >
      <div className="h-1 w-full bg-gradient-to-r from-[#80bc00] to-[#15803d]" />
      <div className="p-9 space-y-5">
        <div className="h-16 w-48 mx-auto rounded bg-[#f3f5f4]" />
        <div className="h-12 w-full rounded-[10px] bg-[#f3f5f4]" />
        <div className="h-12 w-full rounded-[10px] bg-[#f3f5f4]" />
        <div className="h-12 w-full rounded-[10px] bg-[#e8ecea]" />
      </div>
    </div>
  );
}

export default function LoginPage() {
  return (
    <div className="min-h-dvh w-full grid grid-cols-1 lg:grid-cols-[minmax(0,1.35fr)_minmax(440px,1fr)] bg-[#081c12] lg:bg-[#f3f5f4]">
      {/*
        DOM order places <main> (login stage with the single <h1>) first so keyboard
        and screen-reader users reach authentication immediately and heading levels
        stay sequential (h1 -> h2). On desktop, CSS order positions it on the right.
      */}
      <main className="relative lg:order-2 min-h-dvh flex flex-col items-center justify-center gap-6 px-4 py-7 sm:px-6 sm:py-10 lg:px-10 lg:py-8 bg-transparent lg:bg-[#f3f5f4] overflow-hidden">
        {/* Mobile/Tablet factory backdrop */}
        <div className="lg:hidden absolute inset-0 pointer-events-none" aria-hidden="true">
          <img
            src="/assets/factory-bintang-toedjoe.webp"
            alt=""
            width={1024}
            height={581}
            fetchPriority="high"
            className="w-full h-full object-cover object-center"
          />
          <div
            className="absolute inset-0"
            style={{
              background:
                "linear-gradient(165deg, rgba(8, 28, 18, 0.88) 0%, rgba(12, 40, 25, 0.78) 48%, rgba(8, 28, 18, 0.92) 100%)",
            }}
          />
        </div>

        <div className="relative z-10 w-full">
          <Suspense fallback={<LoginFormFallback />}>
            <LoginForm />
          </Suspense>
        </div>

        {/* Tablet & Mobile contextual site footer (preserves plant scope when desktop aside collapses) */}
        <footer className="lg:hidden relative z-10 w-full max-w-[440px] text-center text-[#d1e7db] px-2">
          <p className="text-xs font-medium text-[#e2f1e8]">
            Department Engineering · Maintenance, Utility, Building &amp; Spare Part
          </p>
          <p className="hidden sm:block text-xs text-[#c4dfd0] mt-1.5 leading-relaxed">
            Jl. Rw. Gelam V No.9, Kawasan Industri Pulogadung, Jakarta Timur 13920 ·{" "}
            <a
              href="tel:+62214605533"
              className="whitespace-nowrap font-medium text-[#e2f1e8] underline decoration-white/35 underline-offset-2 hover:decoration-white"
            >
              Telp. (021) 4605533
            </a>
          </p>
        </footer>
      </main>

      {/* Desktop Left Panel: PT Bintang Toedjoe Factory Context & 4-Division Engineering Scope */}
      <aside
        aria-label="Informasi Site Pulogadung dan Ruang Lingkup CMMS"
        className="hidden lg:flex lg:order-1 relative min-h-dvh flex-col justify-between px-8 xl:px-12 2xl:px-16 py-7 xl:py-9 bg-[#081c12] text-white overflow-hidden"
      >
        {/* Real factory photography as non-lazy high-priority hero background */}
        <img
          src="/assets/factory-bintang-toedjoe.webp"
          alt=""
          width={1024}
          height={581}
          fetchPriority="high"
          aria-hidden="true"
          className="absolute inset-0 w-full h-full object-cover object-center pointer-events-none select-none"
        />
        <div
          aria-hidden="true"
          className="absolute inset-0 pointer-events-none"
          style={{
            background:
              "linear-gradient(165deg, rgba(8, 28, 18, 0.89) 0%, rgba(11, 35, 22, 0.78) 46%, rgba(8, 28, 18, 0.91) 100%)",
          }}
        />

        <div className="relative z-10 flex flex-col justify-between flex-1 w-full">
          {/* Top Bar: Corporate Identity + Live WIB Clock aligned edge-to-edge */}
          <header className="flex items-center justify-between gap-6 border-b border-white/15 pb-4">
            <div>
              <p className="text-sm font-semibold text-[#9ad419]">
                PT Bintang Toedjoe · A Kalbe Company
              </p>
              <p className="text-xs text-[#c4dfd0] mt-0.5">
                Site Pulogadung · Department Engineering
              </p>
            </div>
            <WibClock />
          </header>

          {/* Main Centered Narrative + 4-Division Grid (tight rhythm, full panel width) */}
          <div className="my-auto py-8 xl:py-10 space-y-8 xl:space-y-10 w-full">
            <div>
              <p className="font-display text-[30px] xl:text-[38px] 2xl:text-[42px] font-extrabold leading-[1.12] text-white max-w-3xl">
                Computerized Maintenance Management System
              </p>
              <p className="text-[14.5px] xl:text-[15.5px] leading-relaxed text-[#e2f1e8] mt-3.5 max-w-2xl">
                Satu basis data operasional terpusat Department Engineering Site Pulogadung
                dengan kendali akses berbasis peran, divisi, area, serta jejak audit ALCOA.
              </p>
            </div>

            <section aria-labelledby="engineering-divisions-heading" className="space-y-4">
              <div className="flex items-baseline justify-between gap-4">
                <h2
                  id="engineering-divisions-heading"
                  className="font-display text-sm font-bold text-[#9ad419]"
                >
                  Ruang Lingkup Department Engineering
                </h2>
                <span className="font-mono-tabular text-xs text-[#d1e7db]">
                  GxP · ALCOA · WIB
                </span>
              </div>

              <ol className="grid grid-cols-2 gap-x-8 xl:gap-x-10 gap-y-5 xl:gap-y-6">
                {ENGINEERING_DIVISIONS.map((div) => (
                  <li
                    key={div.code}
                    className="border-t border-white/20 pt-3.5"
                  >
                    <div className="flex items-baseline gap-2.5">
                      <span className="font-mono-tabular text-xs font-semibold text-[#9ad419]">
                        {div.code}
                      </span>
                      <h3 className="font-display text-[15px] xl:text-base font-bold text-white">
                        {div.name}
                      </h3>
                    </div>
                    <p className="text-[13px] xl:text-[14px] leading-relaxed text-[#d1e7db] mt-1.5">
                      {div.scope}
                    </p>
                  </li>
                ))}
              </ol>
            </section>
          </div>

          {/* Footer: Verified Pulogadung Plant Identity aligned edge-to-edge */}
          <footer className="border-t border-white/15 pt-4 text-[13px] leading-relaxed text-[#c4dfd0] flex flex-wrap items-baseline justify-between gap-x-6 gap-y-1">
            <p>
              Jl. Rw. Gelam V No.9, Kawasan Industri Pulogadung, Jakarta Timur 13920
            </p>
            <p className="flex items-baseline gap-3 text-[#e2f1e8]">
              <span className="text-[#c4dfd0]">Zona Waktu WIB (GMT+7)</span>
              <span aria-hidden="true" className="text-white/35">·</span>
              <a
                href="tel:+62214605533"
                className="whitespace-nowrap font-medium text-[#e2f1e8] underline decoration-white/35 underline-offset-2 hover:decoration-white transition-colors"
              >
                Telp. (021) 4605533
              </a>
            </p>
          </footer>
        </div>
      </aside>
    </div>
  );
}
