import { useCallback, useMemo, useState } from "react";
import { api, isMock } from "@/lib/api";
import { SessionContext } from "@/lib/session";
import { cn } from "@/lib/utils";
import { AccountsPage } from "@/pages/accounts";
import { FollowupsPage } from "@/pages/followups";
import { LeadsPage } from "@/pages/leads";
import { LoginPage } from "@/pages/login";

type Page = "followups" | "leads" | "accounts";

export default function App() {
  const [authed, setAuthed] = useState(false);
  const [notice, setNotice] = useState("");
  const [page, setPage] = useState<Page>("followups");
  const [followCount, setFollowCount] = useState<number | null>(null);

  const expire = useCallback(() => {
    setAuthed(false);
    setNotice("Sesi login habis, silakan masuk lagi.");
  }, []);
  const session = useMemo(() => ({ expire }), [expire]);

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
    { id: "followups", label: "Follow up hari ini", badge: followCount },
    { id: "leads", label: "Leads" },
    { id: "accounts", label: "Nomor WhatsApp" },
  ];

  return (
    <SessionContext.Provider value={session}>
      <div className="flex h-full">
        <aside className="flex w-[196px] shrink-0 flex-col border-r border-line px-2 py-4">
          <div className="px-2 pb-5">
            <div className="text-sm font-semibold tracking-[0.08em] text-accent uppercase">Siap Digital</div>
            <div className="text-ink-3">Admin leads</div>
          </div>
          <nav className="space-y-0.5">
            {nav.map((n) => (
              <button
                key={n.id}
                onClick={() => setPage(n.id)}
                className={cn(
                  "flex w-full items-center rounded-[5px] px-2 py-1.5 text-left",
                  page === n.id ? "bg-surface font-medium text-ink shadow-[0_0_0_1px_var(--color-line)]" : "text-ink-2 hover:bg-black/[0.04]",
                )}
              >
                {n.label}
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
          {page === "followups" && <FollowupsPage onCount={setFollowCount} />}
          {page === "leads" && <LeadsPage />}
          {page === "accounts" && <AccountsPage />}
        </main>
      </div>
    </SessionContext.Provider>
  );
}
