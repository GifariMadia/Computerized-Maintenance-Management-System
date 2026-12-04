"use client";

import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { Suspense, useEffect, useState, type ReactNode } from "react";
import { clearPilotSession, loadPilotSession, submitLogout } from "@/features/core/auth-api";
import { apiFetch, apiFetchWithStatus, getApiBaseUrl } from "@/lib/api-client";
import type { AuthUser, LoginResponse } from "@/lib/types";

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
    ],
  },
  {
    href: "/maintenance",
    label: "Modul 3: Pemeliharaan",
    links: [
      { href: "/maintenance?tab=work-orders", label: "Work Order" },
      { href: "/maintenance?tab=breakdowns", label: "Breakdown" },
      { href: "/maintenance?tab=pm", label: "Preventive Maintenance" },
      { href: "/maintenance?tab=inspections-parts", label: "Inspeksi & Spare Part" },
    ],
  },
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
        aria-current={(item.href === "/" ? pathname === "/" : pathname === item.href || pathname.startsWith(`${item.href}/`)) ? "page" : undefined}
        className={`flex items-center justify-between px-3 py-2.5 rounded-lg text-sm transition-colors ${(item.href === "/" ? pathname === "/" : pathname === item.href || pathname.startsWith(`${item.href}/`)) ? "bg-[#153c26] font-semibold text-white" : "hover:bg-[#0d2618]"}`}
      >
        <span>{item.label}</span>
        {item.tag && <span className="text-[11px] px-2 py-0.5 rounded bg-slate-800 text-slate-300">{item.tag}</span>}
      </Link>
      {item.links && (pathname === item.href || pathname.startsWith(`${item.href}/`)) && (
        <ul className="mb-2 ml-4 border-l border-white/20 pl-2">
          {item.links.map((link) => {
            const isMaintenanceLink = item.href === "/maintenance";
            const query = new URLSearchParams(link.href.split("?")[1]);
            const section = isMaintenanceLink ? query.get("tab") || "work-orders"
              : link.href === "/assets" ? "register"
              : link.href === "/assets/new" ? "new"
              : link.href === "/assets/roles" ? "roles"
              : query.get("view") || "";
            const currentTab = params.get("tab") || "work-orders";
            const isCurrent = isMaintenanceLink
              ? pathname === "/maintenance" && currentTab === section
              : isAssetPage && active === section;
            const assetId = pathname === "/maintenance" ? params.get("asset_id") : null;
            if (isMaintenanceLink && assetId) query.set("asset_id", assetId);
            const href = isMaintenanceLink ? `/maintenance?${query.toString()}`
              : selectedId && ["specifications", "machine-card", "approvals", "deactivation"].includes(section)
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
                    : "text-slate-200 hover:bg-[#0d2618] hover:text-white"}`}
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
  const router = useRouter();
  const isLocalQa = process.env.NODE_ENV === "development" && process.env.NEXT_PUBLIC_CMMS_QA_MODE === "true";
  const [menuOpen, setMenuOpen] = useState(true);
  const [pilotSession, setPilotSession] = useState<LoginResponse | null>(null);
  const [liveUser, setLiveUser] = useState<AuthUser | null>(null);
  const [logoutError, setLogoutError] = useState("");
  const [qaStatus, setQaStatus] = useState<"checking" | "ready" | "error">(isLocalQa ? "checking" : "ready");
  const [qaRetry, setQaRetry] = useState(0);

  useEffect(() => {
    if (!isLocalQa) return;
    let cancelled = false;
    async function connectQaSession() {
      try {
        const api = new URL(getApiBaseUrl(), window.location.origin);
        const localHosts = ["localhost", "127.0.0.1", "[::1]"];
        if (!localHosts.includes(window.location.hostname) || !localHosts.includes(api.hostname) || api.port !== "18080" || api.protocol !== "http:") {
          throw new Error("Pilot hanya tersedia pada server uji lokal.");
        }
        const current = await apiFetchWithStatus<{ user: AuthUser }>("/auth/me");
        let user = current.envelope.success ? current.envelope.data?.user : undefined;
        if (!user && current.status === 401) {
          const login = await apiFetchWithStatus<LoginResponse>("/auth/login", {
            method: "POST",
            body: JSON.stringify({ identifier: "qa.supervisor", password: "PilotQA-2026!" }),
          });
          if (!login.envelope.success) throw new Error("Sesi uji tidak tersedia.");
          user = login.envelope.data?.user;
        }
        if (!user) throw new Error("Sesi uji tidak tersedia.");
        if (!cancelled) {
          clearPilotSession();
          setPilotSession(null);
          setLiveUser(user);
          setQaStatus("ready");
        }
      } catch {
        if (!cancelled) setQaStatus("error");
      }
    }
    void connectQaSession();
    return () => { cancelled = true; };
  }, [isLocalQa, qaRetry]);

  useEffect(() => {
    if (isLocalQa && qaStatus === "ready" && (pathname === "/" || pathname === "/login")) {
      router.replace("/assets");
    }
  }, [isLocalQa, pathname, qaStatus, router]);

  useEffect(() => {
    if (isLocalQa) return;
    let cancelled = false;
    queueMicrotask(() => {
      if (cancelled) return;
      const pilot = loadPilotSession();
      setPilotSession(pilot);
      if (pilot) { setLiveUser(null); return; }
      void apiFetch<{ user: AuthUser }>("/auth/me").then((result) => {
        if (!cancelled) setLiveUser(result.success ? result.data?.user ?? null : null);
      }).catch(() => { if (!cancelled) setLiveUser(null); });
    });
    return () => { cancelled = true; };
  }, [isLocalQa, pathname]);
  async function handleLogout() {
    setLogoutError("");
    if (!await submitLogout()) {
      setLogoutError("Logout belum dapat dipastikan. Periksa koneksi dan coba lagi.");
      return;
    }
    setPilotSession(null);
    setLiveUser(null);
    router.push("/login?reason=logged_out");
  }
  const navItems = isLocalQa ? NAV_ITEMS.filter((item) => item.href === "/assets" || item.href === "/maintenance") : NAV_ITEMS;

  const qaBanner = process.env.NEXT_PUBLIC_CMMS_QA_MODE === "true" && (
    <div role="status" className="bg-amber-100 px-4 py-2 text-center text-xs font-semibold text-amber-950 print:hidden">
      Pilot lokal · Sebagian aset dan spare part berasal dari dokumen · Divisi, status dan tingkat kritis perlu verifikasi · Akun dan transaksi untuk pengujian
    </div>
  );
  if (isLocalQa && (qaStatus !== "ready" || pathname === "/" || pathname === "/login")) {
    return (
      <main className="min-h-screen bg-[var(--paper)] p-6">
        {qaBanner}
        <div className="mx-auto mt-8 max-w-xl rounded-xl border border-slate-200 bg-white p-6" role={qaStatus === "error" ? "alert" : "status"}>
          {qaStatus === "error" ? (
            <>
              <p className="font-semibold">Pilot Modul 2 dan 3 belum dapat terhubung.</p>
              <p className="mt-2 text-sm text-slate-600">Pastikan server uji lokal aktif, lalu coba kembali. Data contoh tidak akan ditampilkan sebagai data tersimpan saat koneksi gagal.</p>
              <button type="button" className="mt-4 rounded-md bg-emerald-800 px-4 py-2 text-sm font-semibold text-white" onClick={() => { setQaStatus("checking"); setQaRetry((value) => value + 1); }}>Coba lagi</button>
            </>
          ) : <p>Menyiapkan Modul 2 dan 3…</p>}
        </div>
      </main>
    );
  }
  if (pathname === "/login" || pathname.startsWith("/login/")) return <>{qaBanner}{children}</>;

  return (
    <div className="min-h-screen flex flex-col lg:flex-row bg-[var(--paper)] text-[var(--ink)] print:block print:bg-white">
      <aside className="w-full lg:w-72 bg-[#081c12] text-slate-100 flex-shrink-0 print:hidden">
        <div className="flex items-center justify-between gap-3 border-b border-white/10 p-4 lg:block lg:p-5">
          <div className="min-w-0">
            <p className="text-xs font-semibold text-[#80bc00]">
              PT Bintang Toedjoe · Site Pulogadung
            </p>
            <h1 className="text-lg font-bold mt-1">CMMS Engineering</h1>
            <p className="hidden text-xs text-[#b9d8c8] mt-1 lg:block">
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
            {menuOpen ? "Tutup menu" : "Buka menu modul"}
          </button>
        </div>
        <nav id="main-navigation" aria-label="Navigasi utama" className={`p-3 space-y-1 lg:block ${menuOpen ? "block" : "hidden"}`}>
          <Suspense fallback={null}>
            <NavigationItems items={navItems} pathname={pathname} onNavigate={() => setMenuOpen(true)} />
          </Suspense>
        </nav>
        <div className={`p-3 border-t border-white/10 lg:block ${menuOpen ? "block" : "hidden"}`}>
          {pilotSession || liveUser ? (
            <div className="rounded-lg bg-[#0d2618] border border-white/10 px-3 py-2.5">
              <p className="text-xs font-semibold text-white truncate">{(pilotSession?.user ?? liveUser)?.full_name}</p>
              <p className="text-[11px] text-[#b9d8c8] truncate mt-0.5">{(pilotSession?.user ?? liveUser)?.username} · {(pilotSession?.user ?? liveUser)?.role}{pilotSession ? " · Pilot Lokal" : ""}</p>
              {!isLocalQa && <button type="button" onClick={handleLogout} className="mt-2.5 w-full min-h-[36px] px-3 rounded-md bg-white/10 hover:bg-white/15 text-xs font-semibold text-white">Keluar dari CMMS</button>}
              {logoutError && <p role="alert" className="mt-2 text-xs text-red-200">{logoutError}</p>}
            </div>
          ) : (
            <Link href="/login" className="block rounded-lg px-3 py-2.5 text-sm text-[#d1e7db] hover:bg-[#153c26]">Portal Login CMMS</Link>
          )}
        </div>
      </aside>
      <main className="min-w-0 flex-1 p-4 sm:p-5 lg:p-8 max-w-6xl w-full mx-auto print:max-w-none print:p-0">
        {qaBanner}
        {children}
      </main>
    </div>
  );
}
