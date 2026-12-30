import { Check, ClipboardCopy, Link2, PanelRightClose, PanelRightOpen, RefreshCw, Trash2 } from "lucide-react";
import { HandlerSwitch } from "@/components/handler";
import { Button } from "@/components/ui/button";
import { accountLabel } from "@/lib/accounts";
import type { Account, InboxChat, Lead } from "@/lib/api";
import { cn, formatPhone } from "@/lib/utils";
import { AnswerNow } from "./answer-now";
import { Avatar } from "./avatar";
import { displayName, isGroup } from "./identity";

export function RoomHeader({
  chat,
  lead,
  accounts,
  copied,
  onCopyLink,
  chatCopied,
  onCopyChat,
  panelOpen,
  onTogglePanel,
  loading,
  onReload,
  onDelete,
  unanswered,
  onAnswered,
  onUseDraft,
}: {
  chat: InboxChat;
  lead: Lead | null;
  accounts: Account[];
  copied: boolean;
  onCopyLink: (leadId: number) => void;
  chatCopied: boolean;
  /** Kosong = belum ada pesan untuk disalin. */
  onCopyChat?: () => void;
  panelOpen: boolean;
  onTogglePanel: () => void;
  loading: boolean;
  onReload: () => void;
  onDelete: () => void;
  /** ID pesan terakhir kalau dari pelanggan dan belum dibalas; kosong = tidak ada. */
  unanswered: string;
  /** Balasan AI sedang dikirim: muat ulang isi chat. */
  onAnswered: () => void;
  /** Pakai draft AI: taruh di kotak ketik. */
  onUseDraft: (text: string) => void;
}) {
  const leadId = lead?.id ?? chat.lead_id;
  return (
    <>
    <header className="flex h-[54px] shrink-0 items-center gap-3 border-l border-line bg-paper px-4">
      <Avatar name={displayName(chat)} seed={chat.chat_id} size="lg" />
      <div className="min-w-0 flex-1">
        <div className="truncate text-[15px] font-medium">{displayName(chat)}</div>
        <div className="truncate text-sm text-ink-3">
          {isGroup(chat) ? "Grup" : chat.phone ? formatPhone(chat.phone) : "Nomor tersembunyi"}
          {" · lewat "}
          {accountLabel(accounts, chat.server, chat.session)}
          {!isGroup(chat) && !chat.lead_id && !lead && " · bukan leads"}
        </div>
      </div>
      <div className="flex shrink-0 items-center gap-0.5">
      <Button
        variant="ghost"
        size="sm"
        disabled={!onCopyChat}
        onClick={onCopyChat}
        aria-label="Salin chat"
        title="Salin isi chat sebagai Markdown, untuk ditinjau AI"
      >
        {chatCopied ? <Check /> : <ClipboardCopy />}
        <span className="hidden 2xl:inline">{chatCopied ? "Tersalin" : "Salin chat"}</span>
      </Button>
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
          <span className="hidden 2xl:inline">Leads</span>
        </Button>
      )}
      <Button variant="ghost" size="icon" onClick={onReload} aria-label="Muat ulang chat" title="Muat ulang">
        <RefreshCw className={cn(loading && "animate-spin")} />
      </Button>
      {!isGroup(chat) && (
        <Button variant="ghost" size="icon" className="hover:text-danger" onClick={onDelete} aria-label="Hapus chat" title="Hapus chat">
          <Trash2 />
        </Button>
      )}
      </div>
    </header>
      {/* Baris sendiri, supaya nama kontak tidak terhimpit di layar laptop. */}
      {leadId && !isGroup(chat) && (
        <div className="flex shrink-0 items-center gap-2.5 border-t border-l border-line bg-paper px-4 py-1.5">
          <HandlerSwitch key={`${chat.server}/${chat.session}/${leadId}`} inline info target={{ server: chat.server, session: chat.session, lead_id: leadId }} />
          {unanswered && (
            <AnswerNow
              key={`${chat.server}/${chat.session}/${leadId}/${unanswered}`}
              target={{ server: chat.server, session: chat.session, lead_id: leadId }}
              name={displayName(chat)}
              onSent={onAnswered}
              onUse={onUseDraft}
            />
          )}
        </div>
      )}
    </>
  );
}
