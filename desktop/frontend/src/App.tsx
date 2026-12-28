import { useCallback, useEffect, useMemo, useState } from "react";
import { api, isMock, isWeb } from "@/lib/api";
import { brandName } from "@/lib/brand";
import { hasWebSession } from "@/lib/web";
import { leadFromHash } from "@/lib/chatlink";
import { SessionContext } from "@/lib/session";
import { cn } from "@/lib/utils";
import { AccountsPage } from "@/pages/accounts";
import { AutoSendPage } from "@/pages/autosend";
import { ChatPage } from "@/pages/chat";
import { FilesPage } from "@/pages/files";
import { FollowupsPage } from "@/pages/followups";
import { LeadsPage } from "@/pages/leads";
import { LoginPage } from "@/pages/login";
import { McpPage } from "@/pages/mcp";
import { RecapPage } from "@/pages/recap";
import { ServersPage } from "@/pages/servers";
import { StatsPage } from "@/pages/stats";
import { TemplatesPage } from "@/pages/templates";

type Page = "stats" | "chat" | "followups" | "leads" | "templates" | "files" | "autosend" | "recap" | "accounts" | "servers" | "mcp";

export default function App() {
  // Web: tetap masuk setelah refresh selama token di sessionStorage masih ada.
  const [authed, setAuthed] = useState(() => isWeb && hasWebSession());
  const [notice, setNotice] = useState("");
  const [page, setPage] = useState<Page>(() => (leadFromHash() ? "chat" : "followups"));

  // Link #chat/<id> yang dibuka di tab yang sama: pindah ke halaman Chat.
  useEffect(() => {
    const onHash = () => {
      if (leadFromHash()) setPage("chat");
    };
    window.addEventListener("hashchange", onHash);
    return () => window.removeEventListener("hashchange", onHash);
  }, []);
  const [followCount, setFollowCount] = useState<number | null>(null);
  const [serverCount, setServerCount] = useState<number | null>(null);

  const expire = useCallback(() => {
    setAuthed(false);
    setNotice("Sesi login habis, silakan masuk lagi.");
  }, []);
  const session = useMemo(() => ({ expire }), [expire]);

  const refreshServers = useCallback(() => {
    api
      .Servers()
      .then((list) => setServerCount(list?.length ?? 0))
      .catch(() => {});
  }, []);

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
    { id: "templates", label: "Template pesan" },
    { id: "files", label: "File siap kirim" },
    { id: "autosend", label: "Auto kirim" },
    { id: "recap", label: "Rekap grup" },
    { id: "accounts", label: "Nomor WhatsApp" },
  ];

  return (
    <SessionContext.Provider value={session}>
      <div className="flex h-full">
        <aside className="flex w-[196px] shrink-0 flex-col border-r border-line px-2 py-4">
          <div className="px-2 pb-5">
            <div className="text-sm font-semibold tracking-[0.08em] text-accent uppercase">{brandName}</div>
            <div className="text-ink-3">Admin leads</div>
          </div>
          <nav className="space-y-0.5">
            {[...nav, { id: "servers" as Page, label: "Server WAHA", badge: null }, { id: "mcp" as Page, label: "Akses MCP", badge: null }].map((n) => (
              <button
                key={n.id}
                onClick={() => {
                  // Pindah menu: lupakan link chat supaya tidak terbuka lagi sendiri.
                  if (location.hash) history.replaceState(null, "", location.pathname + location.search);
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
          {page === "recap" && <RecapPage />}
          {page === "accounts" && <AccountsPage onGoServers={() => setPage("servers")} />}
          {page === "servers" && <ServersPage onChanged={refreshServers} />}
          {page === "mcp" && <McpPage />}
        </main>
      </div>
    </SessionContext.Provider>
  );
}
