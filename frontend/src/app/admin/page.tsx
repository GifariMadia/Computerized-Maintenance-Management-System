import type { Metadata } from "next";
import { AdminCoreWorkspace } from "@/features/core/AdminCoreWorkspace";

export const metadata: Metadata = {
  title: "Core Platform: Auth, RBAC & Audit Trail",
  description:
    "Konsol administrasi Track 1 CMMS PT Bintang Toedjoe Site Pulogadung untuk OAuth2/OIDC SSO, kebijakan sesi URS 1.1, matriks RBAC 4 Divisi Engineering (URS 1.2), dan Audit Trail Immutable ALCOA (URS 1.4).",
};

export default function AdminCoreModulePage() {
  return <AdminCoreWorkspace />;
}
