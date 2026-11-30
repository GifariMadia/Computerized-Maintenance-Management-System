"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import type { ReactNode } from "react";

const NAV_ITEMS = [
  { href: "/", label: "Ringkasan Sistem", tag: "Home" },
  { href: "/dashboard", label: "Modul 1: Dashboard & Analitik", tag: "Rainer" },
  { href: "/assets", label: "Modul 2: Data Aset & Kartu Mesin", tag: "Lovi" },
  { href: "/maintenance", label: "Modul 3: Breakdown, PM & Inspeksi", tag: "Track 4" },
  { href: "/admin", label: "Core: Auth, RBAC & Audit Trail", tag: "Gifari" },
];

export function AppShell({ children }: { children: ReactNode }) {
  const pathname = usePathname();

  if (pathname === "/login" || pathname.startsWith("/login/")) {
    return <>{children}</>;
  }

  return (
    <div className="min-h-screen flex flex-col lg:flex-row bg-[var(--paper)] text-[var(--ink)]">
      <aside className="w-full lg:w-72 bg-[#081c12] text-slate-100 flex-shrink-0 flex flex-col justify-between">
        <div>
          <div className="p-5 border-b border-white/10">
            <p className="text-xs font-semibold text-[#80bc00]">
              PT Bintang Toedjoe · Site Pulogadung
            </p>
            <h1 className="text-lg font-bold mt-1 text-white">CMMS Engineering</h1>
            <p className="text-xs text-[#b9d8c8] mt-1">
              Maintenance · Utility · Building · Spare Part
            </p>
          </div>
          <nav className="p-3 space-y-1" aria-label="Navigasi utama CMMS">
            {NAV_ITEMS.map((item) => {
              const isActive =
                item.href === "/" ? pathname === "/" : pathname.startsWith(item.href);
              return (
                <Link
                  key={item.href}
                  href={item.href}
                  aria-current={isActive ? "page" : undefined}
                  className={`flex items-center justify-between px-3 py-2.5 rounded-lg text-sm transition-colors ${
                    isActive
                      ? "bg-[#153c26] text-white font-semibold"
                      : "text-slate-200 hover:bg-[#0d2618]"
                  }`}
                >
                  <span>{item.label}</span>
                  <span className="text-[11px] px-2 py-0.5 rounded bg-white/10 text-[#d1e7db]">
                    {item.tag}
                  </span>
                </Link>
              );
            })}
          </nav>
        </div>

        <div className="p-3 border-t border-white/10">
          <Link
            href="/login"
            className="flex items-center justify-between px-3 py-2.5 rounded-lg text-sm text-[#d1e7db] hover:bg-[#153c26] hover:text-white transition-colors"
          >
            <span>Portal Login CMMS</span>
            <span className="text-[11px] px-2 py-0.5 rounded bg-[#80bc00]/20 text-[#b7e84d] font-medium">
              URS 1.1
            </span>
          </Link>
        </div>
      </aside>
      <main className="flex-1 p-5 lg:p-8 max-w-6xl w-full mx-auto">
        {children}
      </main>
    </div>
  );
}
