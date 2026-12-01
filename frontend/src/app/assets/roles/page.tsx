import Link from "next/link";

const ROLES = [
  {
    name: "Teknisi",
    scope: "Mengajukan pekerjaan pada aset.",
    items: [
      "Mengajukan perubahan data aset untuk disetujui.",
      "Mengajukan penonaktifan aset untuk disetujui.",
      "Pengajuan pendaftaran aset baru masih disiapkan.",
    ],
  },
  {
    name: "Supervisor",
    scope: "Terbatas pada divisi yang ditugaskan.",
    items: [
      "Melihat aset dalam divisinya.",
      "Meninjau dan menyetujui permintaan sesuai hak persetujuannya.",
      "Penonaktifan aset kritis memerlukan persetujuan manajer.",
    ],
  },
  {
    name: "Manajer",
    scope: "Mencakup seluruh divisi.",
    items: [
      "Melihat aset lintas divisi.",
      "Meninjau permintaan sesuai hak persetujuannya.",
      "Menyetujui penonaktifan aset kritis.",
    ],
  },
  {
    name: "Admin",
    scope: "Pengaturan akun dan hak akses berada di bagian Core.",
    items: [
      "Hak admin untuk tindakan pada aset perlu disepakati bersama tim.",
    ],
  },
];

export default function AssetRolesPage() {
  return (
    <div className="space-y-4">
      <div>
        <h2 className="text-xl font-bold">Peran dan persetujuan</h2>
        <p className="mt-1 text-sm text-slate-600">Gambaran pembagian tugas pada Modul 2.</p>
      </div>
      <p role="status" className="rounded-lg border border-amber-200 bg-amber-50 p-4 text-sm text-amber-950">
        Halaman ini menunjukkan aturan yang sedang disiapkan. Login per pengguna dan tampilan sesuai akun masih menunggu integrasi Core.
      </p>
      <div className="grid gap-4 sm:grid-cols-2">
        {ROLES.map((role) => (
          <section key={role.name} className="rounded-xl border border-slate-200 bg-white p-5" aria-labelledby={`role-${role.name}`}>
            <h3 id={`role-${role.name}`} className="text-lg font-semibold">{role.name}</h3>
            <p className="mt-1 text-sm text-slate-600">{role.scope}</p>
            <ul className="mt-3 list-disc space-y-2 pl-5 text-sm text-slate-700">
              {role.items.map((item) => <li key={item}>{item}</li>)}
            </ul>
          </section>
        ))}
      </div>
      <Link href="/assets" className="inline-block rounded-lg bg-emerald-700 px-4 py-2 text-sm font-semibold text-white hover:bg-emerald-800 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-emerald-700">
        Kembali ke daftar aset
      </Link>
    </div>
  );
}
