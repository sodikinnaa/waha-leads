// Kotak ketik: teks, lampiran, dan balasan cepat lewat "/".

import { Bookmark, Paperclip, SendHorizontal } from "lucide-react";
import { useEffect, useRef, type KeyboardEvent } from "react";
import { FILE_TYPES } from "@/lib/api";
import { cn } from "@/lib/utils";
import type { Fill } from "./quick-reply";
import { QuickReplyDialog } from "./quick-reply-dialog";
import { QuickReplyPicker } from "./quick-reply-picker";
import { useQuickPicker } from "./use-quick-picker";

export function Composer({
  text,
  setText,
  disabled,
  sending,
  onSend,
  onFiles,
  onSaved,
  fill,
}: {
  text: string;
  setText: (v: string) => void;
  disabled: boolean;
  sending: boolean;
  onSend: () => void;
  onFiles: (files: FileList) => void;
  onSaved: () => void;
  /** Data leads untuk mengisi {nama} dkk. di balasan cepat. */
  fill: Fill;
}) {
  const ref = useRef<HTMLTextAreaElement>(null);
  const picker = useRef<HTMLInputElement>(null);
  const quick = useQuickPicker({ text, setText, disabled, fill, input: ref });

  // Tinggi kotak ketik mengikuti isi, paling tinggi 6 baris.
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    el.style.height = "auto";
    el.style.height = Math.min(el.scrollHeight, 6 * 20 + 18) + "px";
  }, [text]);

  function submit() {
    if (!text.trim() || disabled || sending) return;
    onSend();
  }

  function onKey(e: KeyboardEvent<HTMLTextAreaElement>) {
    if (quick.onKey(e)) return; // picker terbuka: Enter tidak boleh mengirim
    if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing) {
      e.preventDefault();
      submit();
    }
  }

  return (
    <>
      <div className="relative flex items-end gap-2 border-t border-line bg-paper px-4 py-2.5" {...quick.focusProps}>
        {quick.open && <QuickReplyPicker quick={quick} />}
        <input
          ref={picker}
          type="file"
          accept={FILE_TYPES.join(",")}
          className="hidden"
          data-testid="file-input"
          onChange={(e) => {
            if (e.target.files?.length) onFiles(e.target.files);
            e.target.value = ""; // file yang sama boleh dipilih lagi
          }}
        />
        <button
          onClick={() => picker.current?.click()}
          disabled={disabled || sending}
          aria-label="Lampirkan file"
          title="Lampirkan gambar atau PDF (maks 16 MB)"
          className="flex size-[38px] shrink-0 items-center justify-center rounded-full text-ink-2 hover:bg-black/[0.05] disabled:opacity-40"
        >
          <Paperclip className="size-[18px]" />
        </button>
        <button
          onClick={onSaved}
          disabled={disabled || sending}
          aria-label="File tersimpan"
          title="Kirim file yang sudah disimpan"
          className="-ml-1 flex size-[38px] shrink-0 items-center justify-center rounded-full text-ink-2 hover:bg-black/[0.05] disabled:opacity-40"
        >
          <Bookmark className="size-[18px]" />
        </button>
        <textarea
          ref={ref}
          rows={1}
          value={text}
          onChange={(e) => setText(e.target.value)}
          onKeyDown={onKey}
          onPaste={(e) => {
            if (!e.clipboardData.files.length) return; // teks biasa: biarkan
            e.preventDefault();
            onFiles(e.clipboardData.files);
          }}
          disabled={disabled}
          placeholder={disabled ? "Pesan tidak bisa dikirim dari sini" : "Ketik pesan"}
          aria-label="Ketik pesan"
          aria-controls={quick.open ? "quick-replies" : undefined}
          aria-activedescendant={quick.open && quick.items[quick.active] ? `quick-reply-${quick.items[quick.active].id}` : undefined}
          className="max-h-[140px] min-h-[38px] flex-1 resize-none rounded-[8px] border border-line bg-surface px-3 py-2 text-[14px] leading-5 outline-none placeholder:text-ink-3 focus:border-line-strong disabled:opacity-60"
        />
        <button
          onClick={submit}
          disabled={disabled || sending || !text.trim()}
          aria-label="Kirim"
          className="flex size-[38px] shrink-0 items-center justify-center rounded-full bg-accent text-white transition-colors hover:bg-accent-hover disabled:opacity-40"
        >
          <SendHorizontal className={cn("size-[18px]", sending && "animate-pulse")} />
        </button>
      </div>
      {/* Di luar kotak ketik supaya fokus di dalam dialog tidak dihitung fokus kotak ketik. */}
      {quick.editing && <QuickReplyDialog quick={quick} />}
    </>
  );
}
