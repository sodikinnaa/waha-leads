// Dialog pratinjau sebelum file dikirim. File baru terkirim setelah tombol
// Kirim; kontak baru minta konfirmasi sekali lagi, sama seperti kirim teks.

import { FileText } from "lucide-react";
import { useEffect, useMemo, useState } from "react";
import { api, errorText, type SavedFile, type SendPreview, type SendResult } from "@/lib/api";
import { useGuard } from "@/lib/session";
import { formatSize } from "./attachment";
import { Button } from "./ui/button";
import { Dialog, DialogContent } from "./ui/dialog";
import { Label, Textarea } from "./ui/input";

export function SendFileDialog({
  file,
  initialCaption,
  to,
  server,
  session,
  recipient,
  sender,
  onClose,
  onSent,
}: {
  /** File dari komputer, atau file siap kirim yang sudah ada di server. */
  file: File | SavedFile;
  initialCaption: string;
  to: string;
  server: string;
  session: string;
  /** Nama leads / nomor tujuan, dan nomor pengirim, untuk ditampilkan. */
  recipient: string;
  sender: string;
  onClose: () => void;
  onSent: (result: SendResult, caption: string) => void;
}) {
  const guard = useGuard();
  const [caption, setCaption] = useState(initialCaption);
  const [cold, setCold] = useState<SendPreview | null>(null);
  const [sending, setSending] = useState(false);
  const [error, setError] = useState("");

  const image = (file instanceof File ? file.type : file.mimetype).startsWith("image/");
  const local = useMemo(() => (image && file instanceof File ? URL.createObjectURL(file) : ""), [file, image]);
  useEffect(() => () => void (local && URL.revokeObjectURL(local)), [local]);
  const [remote, setRemote] = useState("");
  useEffect(() => {
    if (!image || file instanceof File) return;
    guard(api.FileURL(file.id))
      .then(setRemote)
      .catch((e) => setError(errorText(e)));
  }, [file, image, guard]);
  const preview = local || remote;

  function dropPreview() {
    if (cold) void api.CancelMessage(cold.confirm_code).catch(() => {});
    setCold(null);
  }

  function close() {
    if (sending) return;
    dropPreview();
    onClose();
  }

  async function send() {
    setSending(true);
    setError("");
    try {
      let p = cold;
      if (!p) {
        p = await guard(api.PrepareFile(to, caption.trim(), server, session, file));
        if (p.cold) {
          setCold(p);
          return;
        }
      }
      onSent(await guard(api.ConfirmMessage(p.confirm_code)), p.text);
    } catch (e) {
      // Kode konfirmasi sekali pakai: percobaan berikutnya mengunggah ulang.
      setCold(null);
      setError(errorText(e));
    } finally {
      setSending(false);
    }
  }

  return (
    <Dialog open onOpenChange={(open) => !open && close()}>
      <DialogContent title="Kirim file" description={`Ke ${recipient} · lewat ${sender}`} className="w-[440px]">
        <div className="space-y-3">
          {image && preview ? (
            <img src={preview} alt={file.name} className="mx-auto max-h-56 max-w-full rounded-[6px] border border-line" />
          ) : (
            <div className="flex items-center gap-3 rounded-[6px] border border-line bg-paper p-3">
              <FileText className="size-8 shrink-0 text-ink-3" aria-hidden />
              <span className="min-w-0 truncate">{file.name}</span>
            </div>
          )}
          <div className="truncate text-sm text-ink-3">
            {file.name} · {formatSize(file.size)}
          </div>
          <div>
            <Label htmlFor="caption">Caption (boleh kosong)</Label>
            <Textarea
              id="caption"
              rows={3}
              value={caption}
              disabled={sending}
              onChange={(e) => {
                setCaption(e.target.value);
                dropPreview();
              }}
            />
          </div>
          {cold && (
            <p className="rounded-[6px] bg-warn-soft px-3 py-2 text-sm text-warn">
              <b>Kontak baru.</b> {cold.note}
            </p>
          )}
          {error && (
            <p role="alert" className="rounded-[6px] bg-danger-soft px-3 py-2 text-sm text-danger">
              {error}
            </p>
          )}
          <div className="flex justify-end gap-2">
            <Button variant="ghost" onClick={close} disabled={sending}>
              Batal
            </Button>
            <Button variant="primary" onClick={() => void send()} disabled={sending}>
              {sending ? "Mengirim…" : cold ? "Tetap kirim" : "Kirim"}
            </Button>
          </div>
        </div>
      </DialogContent>
    </Dialog>
  );
}
