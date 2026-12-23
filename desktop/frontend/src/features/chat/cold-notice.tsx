import { Button } from "@/components/ui/button";
import type { SendPreview } from "@/lib/api";

/** Kontak baru: minta konfirmasi sebelum pesan dikirim. */
export function ColdNotice({
  preview,
  sending,
  onCancel,
  onConfirm,
}: {
  preview: SendPreview;
  sending: boolean;
  onCancel: () => void;
  onConfirm: () => void;
}) {
  return (
    <div className="flex shrink-0 items-center gap-3 border-t border-l border-line bg-warn-soft px-4 py-2 text-sm text-warn">
      <span className="min-w-0 flex-1">
        <b>Kontak baru.</b> {preview.note}
      </span>
      <Button variant="ghost" size="sm" onClick={onCancel}>
        Batal
      </Button>
      <Button variant="primary" size="sm" disabled={sending} onClick={onConfirm}>
        Tetap kirim
      </Button>
    </div>
  );
}
