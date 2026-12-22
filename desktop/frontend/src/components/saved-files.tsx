// Pilih salah satu file siap kirim untuk chat yang sedang dibuka.

import { FileText } from "lucide-react";
import { useEffect, useState } from "react";
import { api, errorText, type SavedFile } from "@/lib/api";
import { useGuard } from "@/lib/session";
import { formatSize } from "./attachment";
import { Dialog, DialogContent } from "./ui/dialog";

export function SavedFilePicker({ onPick, onClose }: { onPick: (f: SavedFile) => void; onClose: () => void }) {
  const guard = useGuard();
  const [files, setFiles] = useState<SavedFile[] | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    guard(api.SavedFiles())
      .then((f) => setFiles(f ?? []))
      .catch((e) => setError(errorText(e)));
  }, [guard]);

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent title="File tersimpan" description="Pilih file, lalu periksa pratinjaunya sebelum dikirim.">
        {error && <p className="text-danger">{error}</p>}
        {!error && !files && <p className="text-ink-3">Memuat…</p>}
        {files?.length === 0 && <p className="text-ink-3">Belum ada. Tambahkan di menu File siap kirim.</p>}
        <ul className="max-h-72 space-y-1 overflow-y-auto">
          {files?.map((f) => (
            <li key={f.id}>
              <button
                onClick={() => onPick(f)}
                className="flex w-full items-center gap-3 rounded-[6px] px-2 py-2 text-left hover:bg-paper"
              >
                <FileText className="size-5 shrink-0 text-ink-3" aria-hidden />
                <span className="min-w-0 flex-1">
                  <span className="block truncate font-medium">{f.label}</span>
                  <span className="block truncate text-sm text-ink-3">
                    {f.name} · {formatSize(f.size)}
                  </span>
                </span>
              </button>
            </li>
          ))}
        </ul>
      </DialogContent>
    </Dialog>
  );
}
