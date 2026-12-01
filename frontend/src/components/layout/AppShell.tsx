"use client";

import Link from "next/link";
import { usePathname, useSearchParams } from "next/navigation";
import { Suspense, useState, type ReactNode } from "react";

const NAV_ITEMS = [
  { href: "/", label: "Ringkasan Sistem", tag: "Home" },
  { href: "/dashboard", label: "Modul 1: Dashboard & Analitik", tag: "Rainer" },
  {
    href: "/assets",
    label: "Modul 2: Data Aset & Kartu Mesin",
    links: [
      { href: "/assets", label: "Daftar aset" },
      { href: "/assets/new", label: "Tambah aset" },
      { href: "/assets?view=specifications", label: "Spesifikasi mesin" },
      { href: "/assets?view=machine-card", label: "Kartu mesin" },
      { href: "/assets?view=approvals", label: "Persetujuan aset" },
      { href: "/assets?view=deactivation", label: "Penonaktifan aset" },
      { href: "/assets/roles", label: "Peran dan persetujuan" },
    ],
  },
  { href: "/maintenance", label: "Modul 3: Breakdown, PM & Inspeksi", tag: "Track 4" },
  { href: "/admin", label: "Core: Auth, RBAC & Audit Trail", tag: "Gifari" },
];

function NavigationItems({ items, pathname, onNavigate }: { items: typeof NAV_ITEMS; pathname: string; onNavigate: () => void }) {
  const params = useSearchParams();
  const parts = pathname.split("/").filter(Boolean);
  const isAssetPage = parts[0] === "assets";
  const selectedId = parts[1] && parts[1] !== "new" && parts[1] !== "roles" ? parts[1] : undefined;
  let active = "";
  if (pathname === "/assets") active = params.get("view") || "register";
  else if (parts[1] === "new") active = "new";
  else if (parts[1] === "roles") active = "roles";
  else if (selectedId) active = parts[2] || "specifications";

  return items.map((item) => (
    <div key={item.href}>
      <Link
        href={item.href}
        onClick={onNavigate}
        className="flex items-center justify-between px-3 py-2.5 rounded-lg text-sm hover:bg-slate-800 transition-colors"
      >
        <span>{item.label}</span>
        {item.tag && <span className="text-[11px] px-2 py-0.5 rounded bg-slate-800 text-slate-300">{item.tag}</span>}
      </Link>
      {item.links && (
        <ul className="mb-2 ml-4 border-l border-slate-700 pl-2">
          {item.links.map((link) => {
            const section = link.href === "/assets" ? "register"
              : link.href === "/assets/new" ? "new"
              : link.href === "/assets/roles" ? "roles"
              : new URLSearchParams(link.href.split("?")[1]).get("view") || "";
            const isCurrent = isAssetPage && active === section;
            const href = selectedId && ["specifications", "machine-card", "approvals", "deactivation"].includes(section)
              ? `/assets/${selectedId}${section === "specifications" ? "" : `/${section}`}`
              : link.href;
            return (
              <li key={link.href}>
                <Link
                  href={href}
                  onClick={onNavigate}
                  aria-current={isCurrent ? "page" : undefined}
                  className={`block rounded-md px-2 py-2.5 text-sm lg:py-1.5 ${isCurrent
                    ? "bg-white font-semibold text-slate-900"
                    : "text-slate-300 hover:bg-slate-800 hover:text-white"}`}
                >
                  {link.label}
                </Link>
              </li>
            );
          })}
        </ul>
      )}
    </div>
  ));
}

export function AppShell({ children }: { children: ReactNode }) {
  const pathname = usePathname();
  const [menuOpen, setMenuOpen] = useState(false);
  const isAssetPage = pathname === "/assets" || pathname.startsWith("/assets/");
  const navItems = isAssetPage ? NAV_ITEMS.filter((item) => item.href === "/assets") : NAV_ITEMS;

  return (
    <div className="min-h-screen flex flex-col lg:flex-row bg-slate-50 text-slate-900 print:block print:bg-white">
      <aside className="w-full lg:w-72 bg-slate-900 text-slate-100 flex-shrink-0 print:hidden">
        <div className="flex items-center justify-between gap-3 border-b border-slate-800 p-4 lg:block lg:p-5">
          <div className="min-w-0">
            <p className="text-xs uppercase tracking-wider text-emerald-400 font-semibold">
              PT Bintang Toedjoe · Site Pulogadung
            </p>
            <h1 className="text-lg font-bold mt-1">CMMS Engineering</h1>
            <p className="hidden text-xs text-slate-400 mt-1 lg:block">
              Maintenance · Utility · Building · Spare Part
            </p>
          </div>
          <button
            type="button"
            aria-expanded={menuOpen}
            aria-controls="main-navigation"
            onClick={() => setMenuOpen(!menuOpen)}
            className="shrink-0 rounded-lg border border-slate-600 px-3 py-2 text-sm font-medium hover:bg-slate-800 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-emerald-400 lg:hidden"
          >
            {menuOpen ? "Tutup menu" : "Menu"}
          </button>
        </div>
        <nav id="main-navigation" aria-label="Navigasi utama" className={`p-3 space-y-1 lg:block ${menuOpen ? "block" : "hidden"}`}>
          <Suspense fallback={null}>
            <NavigationItems items={navItems} pathname={pathname} onNavigate={() => setMenuOpen(false)} />
          </Suspense>
        </nav>
      </aside>
      <main className="min-w-0 flex-1 p-4 sm:p-5 lg:p-8 max-w-6xl w-full mx-auto print:max-w-none print:p-0">
        {children}
      </main>
    </div>
  );
}
