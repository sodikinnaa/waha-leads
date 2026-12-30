// Draft balasan dari AI: jenis pesannya, kenapa tidak dikirim otomatis, dan
// isinya. Menulis draft terpisah dari mengirim: draft yang tidak boleh dikirim
// AI tetap bisa disalin, diubah, atau dipakai CS. Dipakai "Balas dengan AI" dan
// "Coba lagi".

import { Check, Copy, Pencil, RefreshCw } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { Button } from "@/components/ui/button";
import { DialogClose } from "@/components/ui/dialog";
import { Textarea } from "@/components/ui/input";
import { MESSAGE_CLASSES, type RetryPreview } from "@/lib/api";

const SOURCES: Record<string, string> = {
  persona: "persona",
  system_prompt: "aturan sistem AI",
  classifier: "jenis pesan",
  output_validation: "pemeriksaan isi",
  backend: "aturan pengiriman",
};

export const hasDraft = (p: RetryPreview) => !!p.reply && p.can_generate_draft !== false;

/** Satu kalimat keadaan draftnya, untuk judul dialog. */
export function draftStatus(p: RetryPreview): string {
  if (!hasDraft(p)) return "Draft belum dibuat.";
  if (p.attachments?.length) return "Draft AI berhasil dibuat. Lampiran membutuhkan pemeriksaan CS sebelum pesan dikirim.";
  return "Draft AI berhasil dibuat. Periksa sebelum dikirim.";
}

export function ReplyDraft({
  incoming,
  preview,
  busy = false,
  onSend,
  onUse,
  onRegenerate,
}: {
  incoming?: string;
  preview: RetryPreview;
  /** AI sedang menulis ulang. */
  busy?: boolean;
  onSend: (text: string) => void;
  /** Taruh di kotak ketik chat. Tidak diisi = tidak ada kotak ketik di halaman ini. */
  onUse?: (text: string) => void;
  onRegenerate: () => void;
}) {
  const [text, setText] = useState(preview.reply ?? "");
  const [editing, setEditing] = useState(false);
  const [copied, setCopied] = useState(false);
  const box = useRef<HTMLTextAreaElement>(null);
  useEffect(() => {
    setText(preview.reply ?? "");
    setEditing(false);
    setCopied(false);
  }, [preview]);
  useEffect(() => {
    if (editing) box.current?.focus();
  }, [editing]);

  const draft = hasDraft(preview);
  const label = MESSAGE_CLASSES[preview.classification ?? ""];
  const clean = text.trim();
  return (
    <>
      {incoming && <p className="mb-2 max-h-28 overflow-y-auto border-l-2 border-line-strong pl-2 break-words whitespace-pre-wrap text-ink-2">{incoming}</p>}
      {draft ? (
        <Textarea ref={box} aria-label="Isi balasan" rows={5} value={text} readOnly={!editing} onChange={(e) => setText(e.target.value)} />
      ) : (
        <p className="text-warn">{preview.error || preview.result}</p>
      )}
      {draft && preview.warning && <p className="mt-1.5 text-sm text-danger">Cek dulu: {preview.warning}</p>}
      {(label || (draft && preview.blocker_reason) || !!preview.attachments?.length) && (
        <div className="mt-2 space-y-0.5 rounded-[5px] bg-paper px-2.5 py-1.5 text-sm text-ink-2">
          {label && (
            <p>
              <span className="font-medium text-ink">{label}.</span> {preview.classification_reason}
            </p>
          )}
          {!!preview.attachments?.length && <p>AI tidak membuka lampirannya ({preview.attachments.join(", ")}); draft ditulis dari teks dan percakapan.</p>}
          {draft && preview.blocker_reason && (
            <p>
              Tidak dikirim otomatis: {preview.blocker_reason}
              {preview.blocker_source && <span className="text-ink-3"> (sumber: {SOURCES[preview.blocker_source] ?? preview.blocker_source})</span>}
            </p>
          )}
        </div>
      )}
      <div className="mt-3 flex flex-wrap items-center justify-end gap-2">
        {draft && (
          <>
            <Button
              size="sm"
              variant="ghost"
              onClick={() => {
                void navigator.clipboard?.writeText(clean).then(() => setCopied(true));
              }}
            >
              {copied ? <Check /> : <Copy />}
              {copied ? "Tersalin" : "Salin draft"}
            </Button>
            <Button size="sm" variant="ghost" disabled={editing} onClick={() => setEditing(true)}>
              <Pencil />
              Edit draft
            </Button>
          </>
        )}
        <Button size="sm" variant="ghost" className="mr-auto" disabled={busy} onClick={onRegenerate}>
          <RefreshCw className={busy ? "animate-spin" : ""} />
          {busy ? "Menulis…" : draft ? "Generate ulang" : "Coba tulis lagi"}
        </Button>
        <DialogClose asChild>
          <Button>Tutup</Button>
        </DialogClose>
        {draft && onUse && preview.can_manual_send !== false && (
          <Button variant={preview.confirm_code ? undefined : "primary"} disabled={busy || !clean} onClick={() => onUse(clean)} title="Taruh di kotak ketik. Kalau dikirim dari sana, chatnya dianggap dibalas CS.">
            Gunakan draft
          </Button>
        )}
        {draft && preview.confirm_code && (
          <Button variant="primary" disabled={busy || !clean} onClick={() => onSend(clean)}>
            Kirim
          </Button>
        )}
      </div>
    </>
  );
}
