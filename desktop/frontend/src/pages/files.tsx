// File siap kirim: unggah sekali, pakai berulang dari Chat atau lewat Claude.

import { Trash2 } from "lucide-react";
import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import { AttachmentView } from "@/components/attachment";
import { Button } from "@/components/ui/button";
import { Dialog, DialogClose, DialogContent } from "@/components/ui/dialog";
import { Input, Label } from "@/components/ui/input";
import { api, errorText, FILE_TYPES, MAX_FILE_SIZE, type SavedFile } from "@/lib/api";
import { useGuard } from "@/lib/session";

export function FilesPage() {
  const guard = useGuard();
  const [files, setFiles] = useState<SavedFile[] | null>(null);
  const [label, setLabel] = useState("");
  const [file, setFile] = useState<File | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [deleting, setDeleting] = useState<SavedFile | null>(null);
  const picker = useRef<HTMLInputElement>(null);

  const load = useCallback(() => {
    guard(api.SavedFiles())
      .then((f) => setFiles(f ?? []))
      .catch((e) => setError(errorText(e)));
  }, [guard]);
  useEffect(load, [load]);

  async function add(e: FormEvent) {
    e.preventDefault();
    if (!file || !label.trim()) return;
    setError("");
    if (!FILE_TYPES.includes(file.type)) return setError("Format tidak didukung. Pakai JPG, PNG, atau PDF.");
    if (file.size > MAX_FILE_SIZE) return setError("File terlalu besar (maksimal 16 MB).");
    setBusy(true);
    try {
      await guard(api.AddSavedFile(label.trim(), file));
      setLabel("");
      setFile(null);
      if (picker.current) picker.current.value = "";
      load();
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  }

  async function remove(f: SavedFile) {
    setDeleting(null);
    setError("");
    try {
      await guard(api.DeleteSavedFile(f.id));
    } catch (err) {
      setError(errorText(err));
    }
    load();
  }

  return (
    <div className="flex h-full min-w-0 flex-col">
      <header className="flex items-center gap-3 border-b border-line px-4 pt-4 pb-3">
        <h1 className="text-xl font-semibold">File siap kirim</h1>
        <span className="text-ink-3">Brosur, price list, dan lainnya. Dipakai dari Chat atau lewat Claude.</span>
      </header>
      <div className="min-h-0 flex-1 overflow-y-auto p-4">
        <div className="max-w-[640px] space-y-5">
          <form onSubmit={add} className="space-y-3 rounded-md border border-line bg-surface p-4">
            <div>
              <Label htmlFor="file-label">Nama</Label>
              <Input
                id="file-label"
                maxLength={60}
                placeholder="Contoh: Price list 2026"
                value={label}
                onChange={(e) => setLabel(e.target.value)}
              />
            </div>
            <div>
              <Label htmlFor="file-upload">File (JPG, PNG, atau PDF, maksimal 16 MB)</Label>
              <input
                ref={picker}
                id="file-upload"
                type="file"
                accept={FILE_TYPES.join(",")}
                className="block w-full text-sm"
                onChange={(e) => setFile(e.target.files?.[0] ?? null)}
              />
            </div>
            <Button variant="primary" type="submit" disabled={busy || !file || !label.trim()}>
              {busy ? "Menyimpan…" : "Simpan file"}
            </Button>
            {error && (
              <p role="alert" className="text-sm text-danger">
                {error}
              </p>
            )}
          </form>

          {files?.length === 0 && <p className="text-ink-3">Belum ada file tersimpan.</p>}
          <ul className="space-y-3">
            {files?.map((f) => (
              <li key={f.id} className="flex items-start gap-3 rounded-md border border-line bg-surface p-3">
                <div className="min-w-0 flex-1">
                  <div className="mb-1.5 truncate font-medium">{f.label}</div>
                  <div className="max-w-[320px]">
                    <AttachmentView file={f} />
                  </div>
                </div>
                <Button variant="ghost" size="icon" aria-label={`Hapus ${f.label}`} title="Hapus" onClick={() => setDeleting(f)}>
                  <Trash2 />
                </Button>
              </li>
            ))}
          </ul>
        </div>
      </div>
      <Dialog open={!!deleting} onOpenChange={(open) => !open && setDeleting(null)}>
        <DialogContent
          title={`Hapus “${deleting?.label ?? ""}”?`}
          description="File yang sudah pernah dikirim tetap ada di riwayat chat."
        >
          <div className="flex justify-end gap-2">
            <DialogClose asChild>
              <Button>Batal</Button>
            </DialogClose>
            <Button variant="danger" onClick={() => deleting && void remove(deleting)}>
              Hapus
            </Button>
          </div>
        </DialogContent>
      </Dialog>
    </div>
  );
}
