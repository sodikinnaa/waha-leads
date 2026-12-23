// Panel kiri: filter nomor, pencarian, tab saringan, dan daftar chat.

import { RefreshCw, Search, X } from "lucide-react";
import { useMemo, useState } from "react";
import { Button } from "@/components/ui/button";
import { NativeSelect } from "@/components/ui/input";
import { accountLabel } from "@/lib/accounts";
import type { Account, InboxChat } from "@/lib/api";
import { cn } from "@/lib/utils";
import { ChatListItem } from "./chat-list-item";
import { accKey, chatKey, displayName } from "./identity";

type Tab = "all" | "unreplied" | "leads" | "others";
const TABS: { id: Tab; label: string }[] = [
  { id: "all", label: "Semua" },
  { id: "unreplied", label: "Belum dibalas" },
  { id: "leads", label: "Leads" },
  { id: "others", label: "Bukan leads" },
];

export function ChatList({
  accounts,
  chats,
  filter,
  onFilter,
  multi,
  loading,
  onReload,
  error,
  warnings,
  activeKey,
  onOpen,
}: {
  accounts: Account[];
  chats: InboxChat[];
  filter: string; // "" = semua nomor, selain itu "server/session"
  onFilter: (v: string) => void;
  /** Tampilkan nomor WA kita di tiap baris. */
  multi: boolean;
  loading: boolean;
  onReload: () => void;
  error: string;
  warnings: string[];
  activeKey: string;
  onOpen: (c: InboxChat) => void;
}) {
  const [showWarn, setShowWarn] = useState(false);
  const [q, setQ] = useState("");
  const [tab, setTab] = useState<Tab>("all");

  const visible = useMemo(() => {
    const needle = q.trim().toLowerCase();
    const digits = needle.replace(/\D/g, "");
    return chats.filter((c) => {
      if (tab === "unreplied" && (c.last_from_me || !c.last_at)) return false;
      if (tab === "leads" && !c.lead_id) return false;
      if (tab === "others" && c.lead_id) return false;
      if (!needle) return true;
      return (
        displayName(c).toLowerCase().includes(needle) ||
        (c.lead_label ?? "").toLowerCase().includes(needle) ||
        (!!digits && c.phone.includes(digits.startsWith("0") ? "62" + digits.slice(1) : digits))
      );
    });
  }, [chats, q, tab]);

  const counts = useMemo(
    () => ({
      all: chats.length,
      unreplied: chats.filter((c) => !c.last_from_me && c.last_at).length,
      leads: chats.filter((c) => c.lead_id).length,
      others: chats.filter((c) => !c.lead_id).length,
    }),
    [chats],
  );

  return (
    <section className="flex w-[340px] shrink-0 flex-col border-r border-line bg-surface xl:w-[380px]">
      <header className="flex h-[54px] shrink-0 items-center gap-2 bg-paper px-3">
        <div className="mr-auto text-lg font-semibold">Chat</div>
        <NativeSelect
          aria-label="Filter nomor WA"
          className="h-7 max-w-[190px] text-sm"
          value={filter}
          onChange={(e) => onFilter(e.target.value)}
        >
          <option value="">Semua nomor ({accounts.length})</option>
          {accounts.map((a) => (
            <option key={accKey(a)} value={accKey(a)}>
              {accountLabel(accounts, a.server, a.session)}
              {a.phone ? ` (${a.session})` : ""}
              {a.status !== "WORKING" ? " · mati" : ""}
            </option>
          ))}
        </NativeSelect>
        <Button variant="ghost" size="icon" onClick={onReload} aria-label="Muat ulang daftar chat" title="Muat ulang">
          <RefreshCw className={cn(loading && "animate-spin")} />
        </Button>
      </header>

      <div className="shrink-0 space-y-2 border-b border-line px-3 py-2">
        <label className="flex h-8 items-center gap-2 rounded-[7px] bg-paper px-2.5 text-ink-3">
          <Search className="size-3.5 shrink-0" />
          <input
            value={q}
            onChange={(e) => setQ(e.target.value)}
            placeholder="Cari nama, label, atau nomor"
            aria-label="Cari chat"
            className="min-w-0 flex-1 bg-transparent text-ink outline-none placeholder:text-ink-3"
          />
          {q && (
            <button onClick={() => setQ("")} aria-label="Hapus pencarian" className="hover:text-ink">
              <X className="size-3.5" />
            </button>
          )}
        </label>
        <div className="flex flex-wrap gap-1.5" role="tablist" aria-label="Saring chat">
          {TABS.map((t) => (
            <button
              key={t.id}
              role="tab"
              aria-selected={tab === t.id}
              onClick={() => setTab(t.id)}
              className={cn(
                "rounded-full px-2.5 py-0.5 text-sm",
                tab === t.id ? "bg-accent-soft font-medium text-accent" : "bg-paper text-ink-2 hover:text-ink",
              )}
            >
              {t.label} <span className="tabular opacity-70">{counts[t.id]}</span>
            </button>
          ))}
        </div>
      </div>

      {error ? (
        <div className="shrink-0 border-b border-line bg-danger-soft px-3 py-1.5 text-sm text-danger">{error}</div>
      ) : (
        warnings.length > 0 && (
          <div className="shrink-0 border-b border-line bg-warn-soft px-3 py-1.5 text-sm text-warn">
            <button onClick={() => setShowWarn((v) => !v)} aria-expanded={showWarn} className="flex w-full items-center gap-2 text-left">
              <span className="min-w-0 flex-1 truncate">
                {warnings.length} nomor tidak bisa dibaca: {warnings.map((w) => w.split(":")[0]).join(", ")}
              </span>
              <span className="shrink-0 underline">{showWarn ? "Tutup" : "Detail"}</span>
            </button>
            {showWarn && (
              <ul className="mt-1.5 max-h-40 list-disc space-y-1 overflow-y-auto pl-4">
                {warnings.map((w) => (
                  <li key={w}>{w}</li>
                ))}
              </ul>
            )}
          </div>
        )
      )}

      <div className="min-h-0 flex-1 overflow-y-auto">
        {visible.map((c) => (
          <ChatListItem
            key={chatKey(c)}
            chat={c}
            active={chatKey(c) === activeKey}
            showNumber={multi}
            accounts={accounts}
            onClick={() => onOpen(c)}
          />
        ))}
        {!visible.length && (
          <div className="px-4 py-10 text-center text-ink-3">
            {loading ? "Memuat chat…" : chats.length ? "Tidak ada chat yang cocok." : "Belum ada chat."}
          </div>
        )}
      </div>
    </section>
  );
}
