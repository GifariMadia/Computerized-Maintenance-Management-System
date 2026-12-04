import Link from "next/link";

type AssetSection = "specifications" | "machine-card" | "approvals" | "deactivation";

export function AssetDetailNavigation({ id, active }: { id: string; active: AssetSection }) {
  const base = `/assets/${encodeURIComponent(id)}`;
  const links: { section: AssetSection; href: string; label: string }[] = [
    { section: "specifications", href: base, label: "Spesifikasi" },
    { section: "machine-card", href: `${base}/machine-card`, label: "Kartu mesin" },
    { section: "approvals", href: `${base}/approvals`, label: "Persetujuan" },
    { section: "deactivation", href: `${base}/deactivation`, label: "Penonaktifan" },
  ];

  return (
    <nav aria-label="Bagian aset" className="flex flex-wrap gap-x-4 gap-y-2 text-sm print:hidden">
      {links.map((link) => (
        <Link
          key={link.section}
          href={link.href}
          aria-current={active === link.section ? "page" : undefined}
          className={active === link.section
            ? "font-semibold text-emerald-800 underline underline-offset-4"
            : "font-medium text-slate-600 hover:text-emerald-800 hover:underline underline-offset-4"}
        >
          {link.label}
        </Link>
      ))}
      <Link href={`/maintenance?asset_id=${encodeURIComponent(id)}`} className="font-medium text-slate-600 hover:text-emerald-800 hover:underline underline-offset-4">
        Pekerjaan aset
      </Link>
    </nav>
  );
}
