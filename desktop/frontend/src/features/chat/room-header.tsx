import { Check, Link2, PanelRightClose, PanelRightOpen, RefreshCw } from "lucide-react";
import { Button } from "@/components/ui/button";
import { accountLabel } from "@/lib/accounts";
import type { Account, InboxChat, Lead } from "@/lib/api";
import { cn, formatPhone } from "@/lib/utils";
import { Avatar } from "./avatar";
import { displayName } from "./identity";

export function RoomHeader({
  chat,
  lead,
  accounts,
  copied,
  onCopyLink,
  panelOpen,
  onTogglePanel,
  loading,
  onReload,
}: {
  chat: InboxChat;
  lead: Lead | null;
  accounts: Account[];
  copied: boolean;
  onCopyLink: (leadId: number) => void;
  panelOpen: boolean;
  onTogglePanel: () => void;
  loading: boolean;
  onReload: () => void;
}) {
  const leadId = lead?.id ?? chat.lead_id;
  return (
    <header className="flex h-[54px] shrink-0 items-center gap-3 border-l border-line bg-paper px-4">
      <Avatar name={displayName(chat)} seed={chat.chat_id} size="lg" />
      <div className="min-w-0 flex-1">
        <div className="truncate text-[15px] font-medium">{displayName(chat)}</div>
        <div className="truncate text-sm text-ink-3">
          {chat.phone ? formatPhone(chat.phone) : "Nomor tersembunyi"}
          {" · lewat "}
          {accountLabel(accounts, chat.server, chat.session)}
          {!chat.lead_id && !lead && " · bukan leads"}
        </div>
      </div>
      {leadId && (
        <Button
          variant="ghost"
          size="sm"
          onClick={() => onCopyLink(leadId)}
          aria-label="Salin link"
          title="Salin link yang langsung membuka chat ini"
        >
          {copied ? <Check /> : <Link2 />}
          {/* Teks hanya di layar lebar, supaya nama kontak tidak terpotong. */}
          <span className="hidden 2xl:inline">{copied ? "Tersalin" : "Salin link"}</span>
        </Button>
      )}
      {lead && (
        <Button variant="ghost" size="sm" onClick={onTogglePanel} aria-label={panelOpen ? "Tutup panel leads" : "Buka panel leads"}>
          {panelOpen ? <PanelRightClose /> : <PanelRightOpen />}
          Leads
        </Button>
      )}
      <Button variant="ghost" size="icon" onClick={onReload} aria-label="Muat ulang chat" title="Muat ulang">
        <RefreshCw className={cn(loading && "animate-spin")} />
      </Button>
    </header>
  );
}
