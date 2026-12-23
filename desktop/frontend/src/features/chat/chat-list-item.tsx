import { Check, Image } from "lucide-react";
import { StatusDot } from "@/components/status";
import { accountLabel } from "@/lib/accounts";
import type { Account, InboxChat } from "@/lib/api";
import { cn } from "@/lib/utils";
import { Avatar } from "./avatar";
import { displayName } from "./identity";
import { listTime } from "./time";

export function ChatListItem({
  chat,
  active,
  showNumber,
  accounts,
  onClick,
}: {
  chat: InboxChat;
  active: boolean;
  showNumber: boolean;
  accounts: Account[];
  onClick: () => void;
}) {
  const name = displayName(chat);
  const waiting = !chat.last_from_me && chat.last_at > 0;
  return (
    <button
      onClick={onClick}
      className={cn("flex w-full items-center gap-3 px-3 text-left", active ? "bg-paper" : "hover:bg-paper/60")}
      data-chat={chat.chat_id}
    >
      <Avatar name={name} seed={chat.chat_id} />
      <span className="min-w-0 flex-1 border-b border-line py-2.5">
        <span className="flex items-baseline gap-2">
          <span className="min-w-0 flex-1 truncate text-[14px] text-ink">{name}</span>
          <span className={cn("tabular shrink-0 text-xs", waiting ? "font-medium text-accent" : "text-ink-3")}>
            {listTime(chat.last_at)}
          </span>
        </span>
        <span className="mt-0.5 flex items-center gap-1.5 text-ink-2">
          {chat.last_from_me && <Check className="size-3.5 shrink-0 text-ink-3" aria-label="Pesan dari kita" />}
          {chat.last_media && <Image className="size-3.5 shrink-0 text-ink-3" aria-hidden />}
          <span className="min-w-0 flex-1 truncate">{chat.last_body || (chat.last_media ? "Media" : "")}</span>
          {waiting && <span className="size-2.5 shrink-0 rounded-full bg-accent" title="Belum dibalas" />}
        </span>
        {(chat.lead_id || showNumber) && (
          <span className="mt-1 flex items-center gap-2 text-xs text-ink-3">
            {chat.lead_status && <StatusDot status={chat.lead_status} className="shrink-0 whitespace-nowrap" />}
            {chat.lead_label && <span className="min-w-0 truncate">{chat.lead_label}</span>}
            {showNumber && (
              <span className="ml-auto shrink-0 truncate rounded-[4px] bg-paper px-1.5" title="Nomor WA kita">
                {accountLabel(accounts, chat.server, chat.session).split(" · ")[0]}
              </span>
            )}
          </span>
        )}
      </span>
    </button>
  );
}
