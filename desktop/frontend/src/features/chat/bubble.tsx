import { Check, Image } from "lucide-react";
import { AttachmentView } from "@/components/attachment";
import type { InboxMessage } from "@/lib/api";
import { cn } from "@/lib/utils";
import { clock } from "./time";

export function Bubble({ m, first }: { m: InboxMessage; first: boolean }) {
  const mine = m.from_me;
  return (
    <div className={cn("flex px-[6%]", mine ? "justify-end" : "justify-start", first ? "mt-2.5" : "mt-0.5")}>
      <div
        className={cn(
          "relative max-w-[65%] rounded-[8px] px-2.5 pt-1.5 pb-1 shadow-[0_1px_0.5px_rgba(0,0,0,0.12)]",
          mine ? "bg-accent-soft" : "bg-surface",
          first && (mine ? "rounded-tr-none" : "rounded-tl-none"),
        )}
        data-from={mine ? "me" : "contact"}
      >
        {m.file && <AttachmentView file={m.file} />}
        {m.has_media && !m.file && (
          <div className="mb-0.5 flex items-center gap-1.5 text-ink-3 italic">
            <Image className="size-3.5" aria-hidden /> Media (buka di HP)
          </div>
        )}
        {m.body && (
          <span className="selectable text-[14px] leading-[19px] break-words whitespace-pre-wrap text-ink">{m.body}</span>
        )}
        <span className="float-right mt-1.5 ml-3 flex translate-y-0.5 items-center gap-0.5 text-[10.5px] text-ink-3">
          {clock(m.ts)}
          {mine && <Check className="size-3" aria-hidden />}
        </span>
      </div>
    </div>
  );
}
