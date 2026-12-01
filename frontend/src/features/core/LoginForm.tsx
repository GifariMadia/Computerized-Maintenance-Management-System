"use client";

import { useRouter, useSearchParams } from "next/navigation";
import {
  useCallback,
  useEffect,
  useId,
  useRef,
  useState,
  type FormEvent,
  type KeyboardEvent,
} from "react";
import {
  loadRememberedIdentifier,
  MAX_LOGIN_ATTEMPTS,
  persistLockout,
  readPersistedLockout,
  resolveSessionNotice,
  sanitizeRedirectPath,
  saveRememberedIdentifier,
  submitLogin,
} from "./auth-api";
import { WibClock } from "./WibClock";

function formatCountdown(secondsLeft: number): string {
  const safe = Math.max(0, secondsLeft);
  const mins = Math.floor(safe / 60);
  const secs = safe % 60;
  return `${String(mins).padStart(2, "0")}:${String(secs).padStart(2, "0")}`;
}

export function LoginForm() {
  const router = useRouter();
  const searchParams = useSearchParams();

  const identifierInputId = useId();
  const passwordInputId = useId();
  const identifierErrorId = useId();
  const passwordErrorId = useId();
  const helpDialogTitleId = useId();

  const identifierRef = useRef<HTMLInputElement>(null);
  const passwordRef = useRef<HTMLInputElement>(null);
  const helpTriggerRef = useRef<HTMLButtonElement>(null);
  const helpCloseRef = useRef<HTMLButtonElement>(null);
  const helpDialogRef = useRef<HTMLDivElement>(null);

  const [identifier, setIdentifier] = useState("");
  const [password, setPassword] = useState("");
  const [rememberId, setRememberId] = useState(false);
  const [showPassword, setShowPassword] = useState(false);
  const [capsLockOn, setCapsLockOn] = useState(false);

  const [fieldErrors, setFieldErrors] = useState<{
    identifier?: string;
    password?: string;
  }>({});
  const [submitting, setSubmitting] = useState(false);
  const [errorBanner, setErrorBanner] = useState<{
    tone: "error" | "warning";
    title: string;
    detail: string;
    remainingAttempts?: number;
  } | null>(null);
  const [successMessage, setSuccessMessage] = useState<string | null>(null);

  const [lockedUntilIso, setLockedUntilIso] = useState<string | null>(null);
  const [lockoutSecondsLeft, setLockoutSecondsLeft] = useState(0);

  const [dismissedReason, setDismissedReason] = useState<string | null>(null);
  const [helpOpen, setHelpOpen] = useState(false);

  const activeReason = searchParams.get("reason");
  const sessionNotice =
    activeReason && dismissedReason !== activeReason
      ? resolveSessionNotice(activeReason)
      : null;

  // Hydrate remembered identifier once on mount without SSR hydration mismatch
  useEffect(() => {
    let cancelled = false;
    queueMicrotask(() => {
      if (cancelled) return;
      const saved = loadRememberedIdentifier();
      if (saved) {
        setIdentifier(saved);
        setRememberId(true);
        const existingLockout = readPersistedLockout(saved);
        if (existingLockout) {
          setLockedUntilIso(existingLockout);
        }
      }
    });
    return () => {
      cancelled = true;
    };
  }, []);

  // Live lockout countdown timer (URS 1.1: temporary lockout after 3 failed attempts)
  useEffect(() => {
    if (!lockedUntilIso) {
      return;
    }

    const updateRemaining = () => {
      const diffMs = Date.parse(lockedUntilIso) - Date.now();
      if (Number.isNaN(diffMs) || diffMs <= 0) {
        setLockoutSecondsLeft(0);
        setLockedUntilIso(null);
        persistLockout(identifier, null);
        return;
      }
      setLockoutSecondsLeft(Math.ceil(diffMs / 1000));
    };

    const immediateTimer = window.setTimeout(updateRemaining, 0);
    const interval = window.setInterval(updateRemaining, 1000);
    return () => {
      window.clearTimeout(immediateTimer);
      window.clearInterval(interval);
    };
  }, [lockedUntilIso, identifier]);

  // Keyboard Escape, Tab focus trap, and background scroll lock for Help Dialog
  useEffect(() => {
    if (!helpOpen) return;

    const previousOverflow = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    helpCloseRef.current?.focus();

    const handleKeyDown = (event: globalThis.KeyboardEvent) => {
      if (event.key === "Escape") {
        event.preventDefault();
        setHelpOpen(false);
        helpTriggerRef.current?.focus();
        return;
      }

      if (event.key === "Tab" && helpDialogRef.current) {
        const focusable = Array.from(
          helpDialogRef.current.querySelectorAll<HTMLElement>(
            'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])'
          )
        );
        if (focusable.length === 0) return;

        const first = focusable[0];
        const last = focusable[focusable.length - 1];
        const active = document.activeElement;

        if (event.shiftKey) {
          if (active === first || !helpDialogRef.current.contains(active)) {
            event.preventDefault();
            last.focus();
          }
        } else if (active === last || !helpDialogRef.current.contains(active)) {
          event.preventDefault();
          first.focus();
        }
      }
    };

    document.addEventListener("keydown", handleKeyDown);
    return () => {
      document.removeEventListener("keydown", handleKeyDown);
      document.body.style.overflow = previousOverflow;
    };
  }, [helpOpen]);

  const closeHelpDialog = useCallback(() => {
    setHelpOpen(false);
    helpTriggerRef.current?.focus();
  }, []);

  const isLocked = Boolean(lockedUntilIso) && lockoutSecondsLeft > 0;

  function handleIdentifierChange(nextValue: string) {
    setIdentifier(nextValue);
    if (fieldErrors.identifier) {
      setFieldErrors((prev) => ({ ...prev, identifier: undefined }));
    }
    if (errorBanner) {
      setErrorBanner(null);
    }
    const storedLockout = readPersistedLockout(nextValue);
    setLockedUntilIso(storedLockout);
  }

  function handlePasswordChange(nextValue: string) {
    setPassword(nextValue);
    if (fieldErrors.password) {
      setFieldErrors((prev) => ({ ...prev, password: undefined }));
    }
    if (errorBanner) {
      setErrorBanner(null);
    }
  }

  function handlePasswordKeyEvent(event: KeyboardEvent<HTMLInputElement>) {
    if (typeof event.getModifierState === "function") {
      setCapsLockOn(event.getModifierState("CapsLock"));
    }
  }

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setSuccessMessage(null);

    if (isLocked) {
      return;
    }

    const trimmedIdentifier = identifier.trim();
    const nextFieldErrors: { identifier?: string; password?: string } = {};

    if (!trimmedIdentifier) {
      nextFieldErrors.identifier = "Masukkan username atau NIK karyawan Anda.";
    }
    if (!password) {
      nextFieldErrors.password = "Masukkan kata sandi akun CMMS Anda.";
    }

    if (nextFieldErrors.identifier || nextFieldErrors.password) {
      setFieldErrors(nextFieldErrors);
      setErrorBanner(null);
      if (nextFieldErrors.identifier) {
        identifierRef.current?.focus();
      } else {
        passwordRef.current?.focus();
      }
      return;
    }

    setFieldErrors({});
    setErrorBanner(null);
    setSubmitting(true);

    const outcome = await submitLogin({
      identifier: trimmedIdentifier,
      password,
      remember_me: rememberId,
    });

    setSubmitting(false);

    if (outcome.ok) {
      saveRememberedIdentifier(trimmedIdentifier, rememberId);
      persistLockout(trimmedIdentifier, null);
      setLockedUntilIso(null);
      setSuccessMessage(
        outcome.mode === "pilot"
          ? `Mode Pilot Lokal: masuk sebagai ${outcome.data.user.full_name}. Mengarahkan ke ruang kerja CMMS...`
          : `Selamat datang, ${outcome.data.user.full_name}. Mengarahkan ke ruang kerja CMMS...`
      );
      const destination = sanitizeRedirectPath(searchParams.get("next"));
      router.push(destination);
      return;
    }

    if (outcome.fieldErrors) {
      setFieldErrors({
        identifier: outcome.fieldErrors.identifier ?? outcome.fieldErrors.username,
        password: outcome.fieldErrors.password,
      });
    }

    if (outcome.kind === "account_locked" && outcome.lockedUntilIso) {
      setLockedUntilIso(outcome.lockedUntilIso);
      persistLockout(trimmedIdentifier, outcome.lockedUntilIso);
      setErrorBanner({
        tone: "error",
        title: "Akun dikunci sementara",
        detail: outcome.message,
      });
      return;
    }

    if (outcome.kind === "invalid_credentials") {
      setErrorBanner({
        tone: "error",
        title: "Autentikasi gagal",
        detail: outcome.message,
        remainingAttempts: outcome.remainingAttempts,
      });
      passwordRef.current?.focus();
      return;
    }

    if (outcome.kind === "endpoint_not_ready" || outcome.kind === "network_error") {
      setErrorBanner({
        tone: "warning",
        title:
          outcome.kind === "endpoint_not_ready"
            ? "Endpoint login belum aktif"
            : "Server API tidak terjangkau",
        detail: outcome.message,
      });
      return;
    }

    setErrorBanner({
      tone: "error",
      title:
        outcome.kind === "account_inactive"
          ? "Akun tidak aktif"
          : outcome.kind === "rate_limited"
            ? "Permintaan dibatasi"
            : "Gagal memproses login",
      detail: outcome.message,
    });
  }

  return (
    <div className="w-full max-w-[440px] mx-auto">
      <div className="relative bg-white rounded-2xl border-0 lg:border lg:border-[#d5ddd9] shadow-[0_18px_44px_rgba(8,28,18,0.28)] lg:shadow-[0_12px_32px_rgba(8,28,18,0.08),0_1px_3px_rgba(8,28,18,0.05)] overflow-hidden">
        {/* Identity Motif: Corporate Bintang Toedjoe top bar */}
        <div
          className="h-1 w-full bg-gradient-to-r from-[#80bc00] to-[#15803d]"
          aria-hidden="true"
        />

        {/* Compact site/WIB bar visible on tablet & mobile where left panel collapses */}
        <div className="lg:hidden px-6 py-2.5 bg-[#f8faf9] border-b border-[#e8ecea]">
          <WibClock compact />
        </div>

        <div className="px-6 py-8 sm:px-9 sm:py-10">
          {/* Official Logo + System Identity Header */}
          <header className="flex flex-col items-center text-center mb-7">
            <img
              src="/assets/bintang-toedjoe-logo.webp"
              alt="PT Bintang Toedjoe, A Kalbe Company"
              width={980}
              height={475}
              fetchPriority="high"
              className="w-[188px] sm:w-[204px] h-auto object-contain mb-4 select-none"
            />
            <h1 className="font-display text-[21px] sm:text-[22px] font-extrabold text-[#0f172a] tracking-tight">
              CMMS Engineering
            </h1>
            <p className="text-[13px] text-[#475569] mt-1">
              Masuk dengan akun Department Engineering Site Pulogadung
            </p>
          </header>

          {/* Session Timeout / Re-Auth Banner (URS 1.1) */}
          {sessionNotice && (
            <div
              role="status"
              className={`mb-5 rounded-lg border px-3.5 py-3 text-[13px] leading-snug flex items-start justify-between gap-3 ${
                sessionNotice.tone === "warning"
                  ? "bg-[#fffbeb] border-[#fde68a] text-[#92400e]"
                  : "bg-[#f0fdf4] border-[#bbf7d0] text-[#166534]"
              }`}
            >
              <div className="flex items-start gap-2.5 min-w-0">
                <svg
                  className="w-4 h-4 mt-0.5 shrink-0"
                  viewBox="0 0 20 20"
                  fill="none"
                  stroke="currentColor"
                  strokeWidth="1.8"
                  aria-hidden="true"
                >
                  <circle cx="10" cy="10" r="8" />
                  <path d="M10 6v4.2l2.6 1.5" strokeLinecap="round" strokeLinejoin="round" />
                </svg>
                <div className="min-w-0">
                  <p className="font-semibold">{sessionNotice.title}</p>
                  <p className="mt-0.5 opacity-95">{sessionNotice.body}</p>
                </div>
              </div>
              <button
                type="button"
                onClick={() => setDismissedReason(activeReason)}
                aria-label="Tutup pemberitahuan sesi"
                className="shrink-0 -mr-2.5 -mt-2 w-11 h-11 rounded-lg flex items-center justify-center hover:bg-black/5 transition-colors"
              >
                <svg
                  className="w-4 h-4"
                  viewBox="0 0 20 20"
                  fill="none"
                  stroke="currentColor"
                  strokeWidth="1.8"
                  aria-hidden="true"
                >
                  <path d="M5.5 5.5l9 9m0-9l-9 9" strokeLinecap="round" />
                </svg>
              </button>
            </div>
          )}

          {/* Active Lockout Countdown Panel (URS 1.1: 3x failed attempts) */}
          {isLocked && (
            <div
              role="alert"
              className="mb-5 rounded-lg border border-[#fecaca] bg-[#fef2f2] px-4 py-3.5 text-[#991b1b]"
            >
              <div className="flex items-center justify-between gap-3">
                <span className="text-[13px] font-bold flex items-center gap-2">
                  <svg
                    className="w-4 h-4 shrink-0"
                    viewBox="0 0 20 20"
                    fill="none"
                    stroke="currentColor"
                    strokeWidth="1.8"
                    aria-hidden="true"
                  >
                    <rect x="4" y="9" width="12" height="8.5" rx="2" />
                    <path d="M7 9V6.5a3 3 0 016 0V9" strokeLinecap="round" />
                  </svg>
                  Akun Terkunci Sementara
                </span>
                <span className="font-mono-tabular text-sm font-bold px-2 py-0.5 rounded bg-white border border-[#fecaca]">
                  {formatCountdown(lockoutSecondsLeft)}
                </span>
              </div>
              <p className="text-[12.5px] leading-relaxed mt-1.5 text-[#7f1d1d]">
                Batas {MAX_LOGIN_ATTEMPTS} kali percobaan gagal tercapai (URS 1.1). Tunggu
                hingga hitung mundur selesai atau hubungi Administrator IT untuk pembukaan
                kunci lebih awal.
              </p>
            </div>
          )}

          {/* Form */}
          <form onSubmit={handleSubmit} noValidate className="space-y-4">
            {/* Identifier (Username / Employee ID) */}
            <div>
              <label
                htmlFor={identifierInputId}
                className="block text-[13px] font-semibold text-[#334155] mb-1.5"
              >
                Username atau NIK Karyawan
              </label>
              <div className="relative flex items-center">
                <input
                  ref={identifierRef}
                  id={identifierInputId}
                  name="identifier"
                  type="text"
                  value={identifier}
                  onChange={(e) => handleIdentifierChange(e.target.value)}
                  autoComplete="username"
                  autoCapitalize="none"
                  spellCheck={false}
                  disabled={submitting}
                  placeholder="Contoh: nama.divisi atau NIK"
                  aria-required="true"
                  aria-invalid={Boolean(fieldErrors.identifier)}
                  aria-describedby={fieldErrors.identifier ? identifierErrorId : undefined}
                  className={`w-full h-12 rounded-[10px] border bg-white pl-3.5 pr-12 text-[14px] text-[#0f172a] placeholder:text-[#64748b] transition-colors ${
                    fieldErrors.identifier
                      ? "border-[#dc2626] focus:border-[#dc2626]"
                      : "border-[#788796] hover:border-[#475569] focus:border-[#527a00]"
                  } disabled:bg-[#f8faf9] disabled:text-[#64748b]`}
                />
                {identifier && !submitting && (
                  <button
                    type="button"
                    onClick={() => {
                      handleIdentifierChange("");
                      identifierRef.current?.focus();
                    }}
                    aria-label="Hapus username atau NIK"
                    className="absolute right-0.5 w-11 h-11 rounded-lg flex items-center justify-center text-[#64748b] hover:text-[#0f172a] hover:bg-[#f1f5f9] transition-colors"
                  >
                    <svg
                      className="w-4 h-4"
                      viewBox="0 0 20 20"
                      fill="none"
                      stroke="currentColor"
                      strokeWidth="1.8"
                      aria-hidden="true"
                    >
                      <path d="M5.5 5.5l9 9m0-9l-9 9" strokeLinecap="round" />
                    </svg>
                  </button>
                )}
              </div>
              {fieldErrors.identifier && (
                <p
                  id={identifierErrorId}
                  role="alert"
                  className="mt-1.5 text-[12.5px] font-medium text-[#991b1b]"
                >
                  {fieldErrors.identifier}
                </p>
              )}
            </div>

            {/* Password */}
            <div>
              <div className="flex items-center justify-between gap-2 mb-1.5">
                <label
                  htmlFor={passwordInputId}
                  className="block text-[13px] font-semibold text-[#334155]"
                >
                  Kata Sandi
                </label>
                {capsLockOn && (
                  <span
                    role="status"
                    className="text-[12px] font-medium text-[#92400e]"
                  >
                    Caps Lock aktif
                  </span>
                )}
              </div>
              <div className="relative flex items-center">
                <input
                  ref={passwordRef}
                  id={passwordInputId}
                  name="password"
                  type={showPassword ? "text" : "password"}
                  value={password}
                  onChange={(e) => handlePasswordChange(e.target.value)}
                  onKeyUp={handlePasswordKeyEvent}
                  onKeyDown={handlePasswordKeyEvent}
                  autoComplete="current-password"
                  disabled={submitting || isLocked}
                  placeholder="Masukkan kata sandi"
                  aria-required="true"
                  aria-invalid={Boolean(fieldErrors.password)}
                  aria-describedby={fieldErrors.password ? passwordErrorId : undefined}
                  className={`w-full h-12 rounded-[10px] border bg-white pl-3.5 pr-12 text-[14px] text-[#0f172a] placeholder:text-[#64748b] transition-colors ${
                    fieldErrors.password
                      ? "border-[#dc2626] focus:border-[#dc2626]"
                      : "border-[#788796] hover:border-[#475569] focus:border-[#527a00]"
                  } disabled:bg-[#f8faf9] disabled:text-[#64748b]`}
                />
                <button
                  type="button"
                  onClick={() => setShowPassword((prev) => !prev)}
                  disabled={submitting || isLocked}
                  aria-label={showPassword ? "Sembunyikan kata sandi" : "Tampilkan kata sandi"}
                  aria-pressed={showPassword}
                  className="absolute right-0.5 w-11 h-11 rounded-lg flex items-center justify-center text-[#475569] hover:text-[#0f172a] hover:bg-[#f1f5f9] transition-colors disabled:opacity-50"
                >
                  {showPassword ? (
                    <svg
                      className="w-[18px] h-[18px]"
                      viewBox="0 0 24 24"
                      fill="none"
                      stroke="currentColor"
                      strokeWidth="1.8"
                      strokeLinecap="round"
                      strokeLinejoin="round"
                      aria-hidden="true"
                    >
                      <path d="M17.94 17.94A10.94 10.94 0 0112 20c-5 0-9.27-3.11-11-8a11.82 11.82 0 013.06-4.61" />
                      <path d="M9.9 4.24A10.94 10.94 0 0112 4c5 0 9.27 3.11 11 8a11.77 11.77 0 01-2.16 3.19" />
                      <path d="M14.12 14.12a3 3 0 11-4.24-4.24" />
                      <path d="M1 1l22 22" />
                    </svg>
                  ) : (
                    <svg
                      className="w-[18px] h-[18px]"
                      viewBox="0 0 24 24"
                      fill="none"
                      stroke="currentColor"
                      strokeWidth="1.8"
                      strokeLinecap="round"
                      strokeLinejoin="round"
                      aria-hidden="true"
                    >
                      <path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z" />
                      <circle cx="12" cy="12" r="3" />
                    </svg>
                  )}
                </button>
              </div>
              {fieldErrors.password && (
                <p
                  id={passwordErrorId}
                  role="alert"
                  className="mt-1.5 text-[12.5px] font-medium text-[#991b1b]"
                >
                  {fieldErrors.password}
                </p>
              )}
            </div>

            {/* Options Row: Remember Username + Help Trigger */}
            <div className="flex items-center justify-between gap-2 pt-0.5">
              <label className="inline-flex items-center gap-2.5 min-h-[44px] text-[13px] text-[#334155] select-none">
                <input
                  type="checkbox"
                  checked={rememberId}
                  onChange={(e) => setRememberId(e.target.checked)}
                  disabled={submitting}
                  className="w-4 h-4 rounded border-[#64748b] accent-[#15803d]"
                />
                <span>Ingat username</span>
              </label>

              <button
                ref={helpTriggerRef}
                type="button"
                onClick={() => setHelpOpen(true)}
                className="min-h-[44px] px-2 -mr-2 rounded-md text-[13px] font-semibold text-[#15803d] hover:text-[#166534] hover:bg-[#f0fdf4] transition-colors"
              >
                Kendala login?
              </button>
            </div>

            {/* Error / Warning Feedback */}
            {errorBanner && !isLocked && (
              <div
                role="alert"
                className={`rounded-lg border px-3.5 py-3 text-[13px] leading-relaxed ${
                  errorBanner.tone === "warning"
                    ? "bg-[#fffbeb] border-[#fde68a] text-[#92400e]"
                    : "bg-[#fef2f2] border-[#fecaca] text-[#991b1b]"
                }`}
              >
                <p className="font-semibold">{errorBanner.title}</p>
                <p className="mt-0.5">{errorBanner.detail}</p>
                {typeof errorBanner.remainingAttempts === "number" && (
                  <p className="mt-1.5 font-mono-tabular text-xs font-semibold">
                    Sisa percobaan: {errorBanner.remainingAttempts} dari {MAX_LOGIN_ATTEMPTS}
                  </p>
                )}
              </div>
            )}

            {/* Success Feedback */}
            {successMessage && (
              <div
                role="status"
                className="rounded-lg border border-[#bbf7d0] bg-[#f0fdf4] px-3.5 py-3 text-[13px] font-medium text-[#166534]"
              >
                {successMessage}
              </div>
            )}

            {/* Primary CTA */}
            <div className="pt-1">
              <button
                type="submit"
                disabled={submitting || isLocked}
                aria-busy={submitting}
                className="w-full h-12 rounded-[10px] bg-[#0d2618] hover:bg-[#153c26] active:bg-[#081c12] text-white font-display text-[14.5px] font-bold tracking-wide transition-colors shadow-[0_4px_14px_rgba(13,38,24,0.2)] disabled:bg-[#475569] disabled:text-white disabled:shadow-none flex items-center justify-center gap-2.5"
              >
                {submitting && (
                  <span
                    className="w-4 h-4 rounded-full border-2 border-white/35 border-t-white animate-spin"
                    aria-hidden="true"
                  />
                )}
                <span>
                  {submitting
                    ? "Memverifikasi akun..."
                    : isLocked
                      ? `Terkunci (${formatCountdown(lockoutSecondsLeft)})`
                      : "Masuk ke CMMS"}
                </span>
              </button>
            </div>
          </form>

          {/* Policy Footnote (verifiable URS 1.1 rule) */}
          <p className="mt-6 pt-5 border-t border-[#e8ecea] text-[12px] leading-relaxed text-[#475569] text-center">
            Seluruh percobaan masuk dicatat pada log autentikasi GxP (URS 1.1). Akun
            terkunci sementara setelah {MAX_LOGIN_ATTEMPTS} kali kesalahan kata sandi.
          </p>
        </div>
      </div>

      {/* Accessible Help Modal Dialog */}
      {helpOpen && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-[#081c12]/65 p-4"
          onClick={(e) => {
            if (e.target === e.currentTarget) {
              closeHelpDialog();
            }
          }}
        >
          <div
            ref={helpDialogRef}
            role="dialog"
            aria-modal="true"
            aria-labelledby={helpDialogTitleId}
            className="w-full max-w-md rounded-xl bg-white border-0 shadow-2xl overflow-hidden"
          >
            <div className="h-1 w-full bg-gradient-to-r from-[#80bc00] to-[#15803d]" aria-hidden="true" />
            <div className="p-6">
              <div className="flex items-start justify-between gap-4">
                <div>
                  <h2
                    id={helpDialogTitleId}
                    className="font-display text-lg font-bold text-[#0f172a]"
                  >
                    Bantuan Akses Akun CMMS
                  </h2>
                  <p className="text-xs text-[#475569] mt-0.5">
                    Prosedur pemulihan akun sesuai kebijakan GxP (URS 1.1)
                  </p>
                </div>
                <button
                  ref={helpCloseRef}
                  type="button"
                  onClick={closeHelpDialog}
                  aria-label="Tutup dialog bantuan login"
                  className="-mr-2 -mt-2 w-11 h-11 rounded-lg flex items-center justify-center text-[#475569] hover:text-[#0f172a] hover:bg-[#f1f5f9] transition-colors"
                >
                  <svg
                    className="w-5 h-5"
                    viewBox="0 0 20 20"
                    fill="none"
                    stroke="currentColor"
                    strokeWidth="1.8"
                    aria-hidden="true"
                  >
                    <path d="M5.5 5.5l9 9m0-9l-9 9" strokeLinecap="round" />
                  </svg>
                </button>
              </div>

              <div className="mt-4 space-y-3 text-[13.5px] leading-relaxed text-[#334155]">
                <p>
                  Demi integritas data ALCOA, reset kata sandi dan pembukaan akun terkunci
                  dilakukan melalui verifikasi Administrator IT atau Supervisor Shift Anda.
                </p>
                <div className="rounded-lg bg-[#f8faf9] border border-[#e2e8f0] p-3.5 space-y-1.5 text-[13px]">
                  <p className="font-semibold text-[#0f172a]">
                    Informasi yang perlu disiapkan:
                  </p>
                  <ul className="list-disc pl-5 space-y-1 text-[#334155]">
                    <li>Nomor Induk Karyawan (NIK) dan nama lengkap</li>
                    <li>Divisi Engineering (Maintenance, Utility, Building, atau Spare Part)</li>
                    <li>Kendala yang dialami (lupa kata sandi, akun terkunci, atau akun baru)</li>
                  </ul>
                </div>
                <div className="rounded-lg border border-[#bbf7d0] bg-[#f0fdf4] px-3.5 py-2.5 text-[13px] text-[#166534]">
                  Kontak Site Pulogadung:{" "}
                  <a
                    href="tel:+62214605533"
                    className="font-semibold tabular-nums text-[#14532d] underline decoration-[#15803d]/50 underline-offset-2 hover:decoration-[#14532d] transition-colors"
                  >
                    (021) 4605533
                  </a>{" "}
                  (Department Engineering / IT Support)
                </div>
              </div>

              <div className="mt-5 flex justify-end">
                <button
                  type="button"
                  onClick={closeHelpDialog}
                  className="h-11 px-5 rounded-lg bg-[#0d2618] hover:bg-[#153c26] text-white text-sm font-semibold transition-colors"
                >
                  Mengerti
                </button>
              </div>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
