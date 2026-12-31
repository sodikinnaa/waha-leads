import { useCallback, useEffect, useMemo, useState } from "react";
import { api, isMock, isWeb } from "@/lib/api";
import { hasWebSession, onWebSession } from "@/lib/web";
import { isAccountsHash, leadFromHash } from "@/lib/chatlink";
import { SessionContext } from "@/lib/session";
import { BrandMark, useBrand } from "@/lib/brand";
import { forms } from "@/lib/forms";
import { cn } from "@/lib/utils";
import { AccountsPage } from "@/pages/accounts";
import { AutoSendPage } from "@/pages/autosend";
import { ChatPage } from "@/pages/chat";
import { ChatGPTPage } from "@/pages/chatgpt";
import { AIPage } from "@/pages/ai";
import { AutoReplyPage } from "@/pages/autoreply";
import { AutoFollowUpPage } from "@/pages/autofollowup";
import { OptOutsPage } from "@/pages/optouts";
import { PersonasPage } from "@/pages/personas";
import { AuditPage } from "@/pages/audit";
import { InsightsPage } from "@/pages/insights";
import { FilesPage } from "@/pages/files";
import { FormsPage, type FormsView } from "@/pages/forms";
import { SettingsPage } from "@/pages/settings";
import { FollowupsPage } from "@/pages/followups";
import { LeadsPage } from "@/pages/leads";
import { LoginPage } from "@/pages/login";
import { McpPage } from "@/pages/mcp";
import { RecapPage } from "@/pages/recap";
import { ServersPage } from "@/pages/servers";
import { StatsPage } from "@/pages/stats";
import { TemplatesPage } from "@/pages/templates";

type Page = "stats" | "optouts" | "chat" | "followups" | "leads" | "templates" | "files" | "autosend" | "autofollowup" | "autoreply" | "personas" | "ai" | "insights" | "forms" | "settings" | "audit" | "recap" | "accounts" | "servers" | "chatgpt" | "mcp";

export default function App() {
  // Web: tetap masuk setelah refresh dan di tab baru selama token tersimpan.
  const [authed, setAuthed] = useState(() => isWeb && hasWebSession());
  const [notice, setNotice] = useState("");
  const [page, setPage] = useState<Page>(() => (leadFromHash() ? "chat" : isAccountsHash() ? "accounts" : "followups"));

  // Link #chat/<id> yang dibuka di tab yang sama: pindah ke halaman Chat.
  useEffect(() => {
    const onHash = () => {
      if (leadFromHash()) setPage("chat");
      else if (isAccountsHash()) setPage("accounts");
    };
    window.addEventListener("hashchange", onHash);
    return () => window.removeEventListener("hashchange", onHash);
  }, []);
  const [followCount, setFollowCount] = useState<number | null>(null);
  const [formCount, setFormCount] = useState<number | null>(null);
  const [formsView, setFormsView] = useState<FormsView>("list");
  // Naik setiap menu Formulir diklik, supaya kembali ke daftar dari editor.
  const [formsKey, setFormsKey] = useState(0);
  const { brand } = useBrand();
  const [stopCount, setStopCount] = useState<number | null>(null);
  const [serverCount, setServerCount] = useState<number | null>(null);

  const expire = useCallback(() => {
    if (isWeb && hasWebSession()) return; // tab lain sudah login ulang
    setAuthed(false);
    setNotice("Sesi login habis, silakan masuk lagi.");
  }, []);
  // Masuk atau keluar di satu tab berlaku untuk tab lain yang terbuka.
  useEffect(() => {
    if (!isWeb) return;
    return onWebSession((ok) => {
      setNotice("");
      setAuthed(ok);
    });
  }, []);
  const session = useMemo(() => ({ expire }), [expire]);

  const refreshServers = useCallback(() => {
    api
      .Servers()
      .then((list) => setServerCount(list?.length ?? 0))
      .catch(() => {});
  }, []);

  // Kontak yang mungkin minta berhenti dan belum diputuskan.
  useEffect(() => {
    if (!authed) return;
    const load = () =>
      api
        .OptOuts()
        .then((r) => setStopCount(r.entries.filter((e) => e.review).length))
        .catch(() => {});
    void load();
    const t = setInterval(load, 60_000);
    return () => clearInterval(t);
  }, [authed]);

  // Jawaban formulir yang ditandai perlu perhatian.
  const refreshForms = useCallback(() => {
    forms
      .attention()
      .then((r) => setFormCount(r.count))
      .catch(() => {});
  }, []);
  useEffect(() => {
    if (!authed) return;
    refreshForms();
    const t = setInterval(refreshForms, 60_000);
    return () => clearInterval(t);
  }, [authed, refreshForms]);

  // Setelah login: kalau belum ada server WAHA, langsung ke halaman Server.
  useEffect(() => {
    if (!authed) return;
    api
      .Servers()
      .then((list) => {
        setServerCount(list?.length ?? 0);
        if (!list?.length) setPage("servers");
      })
      .catch(() => {});
  }, [authed]);

  if (!authed) {
    return (
      <LoginPage
        notice={notice}
        onLogin={() => {
          setNotice("");
          setAuthed(true);
        }}
      />
    );
  }

  const nav: { id: Page; label: string; badge?: number | null }[] = [
    { id: "stats", label: "Ringkasan" },
    { id: "chat", label: "Chat" },
    { id: "followups", label: "Follow up hari ini", badge: followCount },
    { id: "leads", label: "Leads" },
    { id: "insights", label: "Intelijen leads" },
    { id: "forms", label: "Formulir", badge: formCount },
    { id: "optouts", label: "Kontak STOP", badge: stopCount },
    { id: "templates", label: "Template pesan" },
    { id: "files", label: "File siap kirim" },
    { id: "autosend", label: "Auto kirim" },
    { id: "autofollowup", label: "Auto follow up" },
    { id: "autoreply", label: "Auto balas" },
    { id: "personas", label: "Persona" },
    { id: "recap", label: "Rekap grup" },
    { id: "accounts", label: "Nomor WhatsApp" },
  ];

  return (
    <SessionContext.Provider value={session}>
      <div className="flex h-full">
        <aside className="flex w-[196px] shrink-0 flex-col border-r border-line px-2 py-4">
          <div className="px-2 pb-5">
            <BrandMark />
            <div className="mt-0.5 text-ink-3">{brand.app_name}</div>
          </div>
          <nav className="space-y-0.5 min-h-0 overflow-y-auto">
            {[...nav, { id: "servers" as Page, label: "Server WAHA", badge: null }, { id: "ai" as Page, label: "Penyedia AI", badge: null }, { id: "chatgpt" as Page, label: "ChatGPT", badge: null }, { id: "mcp" as Page, label: "Akses MCP", badge: null }, { id: "audit" as Page, label: "Biaya AI & audit", badge: null }, { id: "settings" as Page, label: "Pengaturan umum", badge: null }].map((n) => (
              <button
                key={n.id}
                onClick={() => {
                  // Pindah menu: lupakan link chat supaya tidak terbuka lagi sendiri.
                  if (location.hash) history.replaceState(null, "", location.pathname + location.search);
                  if (n.id === "forms") {
                    setFormsView("list");
                    setFormsKey((k) => k + 1);
                  }
                  setPage(n.id);
                }}
                className={cn(
                  "flex w-full items-center rounded-[5px] px-2 py-1.5 text-left",
                  n.id === "servers" && "!mt-5",
                  page === n.id ? "bg-surface font-medium text-ink shadow-[0_0_0_1px_var(--color-line)]" : "text-ink-2 hover:bg-black/[0.04]",
                )}
              >
                {n.label}
                {n.id === "servers" && serverCount === 0 && <span className="ml-auto size-[7px] rounded-full bg-warn" title="Belum ada server" />}
                {n.badge ? (
                  <span className="tabular ml-auto rounded-[4px] bg-accent px-1.5 text-sm font-medium text-white">{n.badge}</span>
                ) : null}
              </button>
            ))}
          </nav>
          <div className="mt-auto px-2 text-sm text-ink-3">
            {isMock && <div className="mb-2 text-warn">Mode contoh</div>}
            <button
              className="hover:text-ink"
              onClick={async () => {
                await api.Logout();
                setAuthed(false);
                setNotice("");
              }}
            >
              Keluar
            </button>
          </div>
        </aside>
        <main className="min-w-0 flex-1 bg-surface">
          {page === "stats" && <StatsPage />}
          {page === "chat" && <ChatPage onGoAccounts={() => setPage("accounts")} />}
          {page === "followups" && <FollowupsPage onCount={setFollowCount} />}
          {page === "leads" && <LeadsPage />}
          {page === "templates" && <TemplatesPage />}
          {page === "files" && <FilesPage />}
          {page === "autosend" && <AutoSendPage />}
          {page === "autofollowup" && <AutoFollowUpPage onGo={setPage} />}
          {page === "autoreply" && <AutoReplyPage onGo={setPage} />}
          {page === "personas" && <PersonasPage />}
          {page === "ai" && <AIPage />}
          {page === "insights" && <InsightsPage />}
          {page === "optouts" && <OptOutsPage onCount={setStopCount} />}
          {page === "forms" && <FormsPage key={formsKey} view={formsView} onView={setFormsView} onAttention={refreshForms} />}
          {page === "settings" && <SettingsPage />}
          {page === "audit" && <AuditPage />}
          {page === "recap" && <RecapPage />}
          {page === "accounts" && <AccountsPage onGoServers={() => setPage("servers")} />}
          {page === "servers" && <ServersPage onChanged={refreshServers} />}
          {page === "chatgpt" && <ChatGPTPage />}
          {page === "mcp" && <McpPage />}
        </main>
      </div>
    </SessionContext.Provider>
  );
}
