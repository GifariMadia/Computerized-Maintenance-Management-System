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
      className="w-full max-w-[440px] mx-auto bg-white rounded-2xl border border-[#e2e8f0] shadow-[0_16px_40px_rgba(8,28,18,0.08)] overflow-hidden"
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
    <div className="min-h-screen w-full grid grid-cols-1 lg:grid-cols-[minmax(0,1.42fr)_minmax(430px,1fr)] bg-[#081c12] lg:bg-white">
      {/*
        DOM order places <main> (login stage with the single <h1>) first so keyboard
        and screen-reader users reach authentication immediately and heading levels
        stay sequential (h1 -> h2). On desktop, CSS order positions it on the right.
      */}
      <main className="relative lg:order-2 min-h-screen flex items-center justify-center px-4 py-8 sm:px-6 lg:px-10 bg-transparent lg:bg-white overflow-hidden">
        {/* Mobile/Tablet factory backdrop (matches Machine-Card responsive focus) */}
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
                "linear-gradient(145deg, rgba(8, 28, 18, 0.94) 0%, rgba(16, 52, 32, 0.90) 55%, rgba(26, 82, 50, 0.86) 100%)",
            }}
          />
        </div>

        <div className="relative z-10 w-full">
          <Suspense fallback={<LoginFormFallback />}>
            <LoginForm />
          </Suspense>
        </div>
      </main>

      {/* Desktop Left Panel: PT Bintang Toedjoe Factory Context & 4-Division Engineering Scope */}
      <aside
        aria-label="Informasi Site Pulogadung dan Ruang Lingkup CMMS"
        className="hidden lg:flex lg:order-1 relative min-h-screen flex-col justify-between px-10 xl:px-14 py-10 bg-[#081c12] text-white overflow-hidden"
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
              "linear-gradient(145deg, rgba(8, 28, 18, 0.94) 0%, rgba(13, 38, 24, 0.90) 52%, rgba(21, 60, 38, 0.85) 100%)",
          }}
        />

        <div className="relative z-10 flex flex-col justify-between h-full gap-10 max-w-2xl">
          {/* Top Brand Masthead + Live WIB Clock */}
          <header className="border-b border-white/15 pb-7">
            <div className="flex items-start justify-between gap-6">
              <div>
                <p className="text-sm font-semibold text-[#9ad419]">
                  PT Bintang Toedjoe · A Kalbe Company
                </p>
                <p className="font-display text-[32px] xl:text-[38px] font-extrabold leading-[1.14] text-white mt-2">
                  Computerized Maintenance Management System
                </p>
              </div>
              <WibClock />
            </div>
            <p className="text-[15px] leading-relaxed text-[#d1e7db] mt-3.5 max-w-xl">
              Satu basis data operasional terpusat Department Engineering Site Pulogadung
              dengan kendali akses berbasis peran, divisi, area, serta jejak audit ALCOA.
            </p>
          </header>

          {/* Middle Section: 4 Engineering Divisions (from Migration 001) */}
          <section aria-labelledby="engineering-divisions-heading" className="space-y-5">
            <div className="flex items-baseline justify-between gap-4">
              <h2
                id="engineering-divisions-heading"
                className="font-display text-sm font-bold text-[#9ad419]"
              >
                Ruang Lingkup Department Engineering
              </h2>
              <span className="font-mono-tabular text-xs text-[#b9d8c8]">
                GxP · ALCOA · WIB
              </span>
            </div>

            <ol className="grid grid-cols-1 xl:grid-cols-2 gap-x-8 gap-y-5">
              {ENGINEERING_DIVISIONS.map((div) => (
                <li
                  key={div.code}
                  className="border-t border-white/15 pt-3.5"
                >
                  <div className="flex items-baseline gap-2.5">
                    <span className="font-mono-tabular text-xs font-semibold text-[#9ad419]">
                      {div.code}
                    </span>
                    <h3 className="font-display text-[15px] font-bold text-white">
                      {div.name}
                    </h3>
                  </div>
                  <p className="text-[13.5px] leading-relaxed text-[#c4dfd0] mt-1">
                    {div.scope}
                  </p>
                </li>
              ))}
            </ol>
          </section>

          {/* Footer: Verified Pulogadung Plant Identity */}
          <footer className="border-t border-white/15 pt-5 text-[13px] leading-relaxed text-[#b9d8c8]">
            <p className="font-medium text-[#d1e7db]">
              Site Pulogadung · Department Engineering · Zona Waktu WIB (GMT+7)
            </p>
            <p className="mt-1">
              Jl. Rw. Gelam V No.9, Kawasan Industri Pulogadung, Jatinegara, Cakung,
              Jakarta Timur 13920 ·{" "}
              <span className="whitespace-nowrap font-mono-tabular">
                Telp. (021) 4605533
              </span>
            </p>
          </footer>
        </div>
      </aside>
    </div>
  );
}
