// Kelola balasan cepat: daftar, tambah, ubah, hapus.

import { Plus } from "lucide-react";
import { useRef, useState, type FormEvent } from "react";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent } from "@/components/ui/dialog";
import { Input, Label, Textarea } from "@/components/ui/input";
import { errorText, TEMPLATE_VARS, type QuickReply } from "@/lib/api";
import type { QuickPicker } from "./use-quick-picker";

export function QuickReplyDialog({ quick }: { quick: QuickPicker }) {
  return (
    <Dialog open onOpenChange={(open) => !open && quick.close()}>
      <DialogContent title="Balasan cepat" description="Ketik / di kolom chat untuk memakainya. Isinya tidak terkirim otomatis.">
        {quick.editing === "list" || !quick.editing ? (
          <List quick={quick} />
        ) : (
          <Form key={quick.editing.id} initial={quick.editing} quick={quick} />
        )}
      </DialogContent>
    </Dialog>
  );
}

function List({ quick }: { quick: QuickPicker }) {
  const [confirm, setConfirm] = useState(0); // id yang menunggu konfirmasi hapus
  const [error, setError] = useState("");

  async function remove(id: number) {
    setError("");
    try {
      await quick.remove(id);
    } catch (e) {
      setError(errorText(e));
    }
  }

  return (
    <div className="space-y-3">
      {(error || quick.error) && <p className="text-danger">{error || quick.error}</p>}
      {!quick.list && !quick.error && <p className="text-ink-3">Memuat…</p>}
      {quick.list?.length === 0 && (
        <p className="text-ink-3">Belum ada balasan cepat. Simpan kalimat yang sering dipakai, lalu panggil dengan /.</p>
      )}
      <ul className="max-h-72 space-y-1 overflow-y-auto">
        {quick.list?.map((r) => (
          <li key={r.id} className="flex items-center gap-2">
            <span className="min-w-0 flex-1">
              <span className="block truncate font-mono text-sm font-medium">/{r.shortcut}</span>
              <span className="block truncate text-sm text-ink-3">{r.body}</span>
            </span>
            <Button variant="ghost" size="sm" onClick={() => quick.edit(r)} aria-label={`Ubah /${r.shortcut}`}>
              Ubah
            </Button>
            <Button
              variant={confirm === r.id ? "danger" : "ghost"}
              size="sm"
              onClick={() => (confirm === r.id ? void remove(r.id) : setConfirm(r.id))}
              aria-label={confirm === r.id ? `Yakin hapus /${r.shortcut}` : `Hapus /${r.shortcut}`}
            >
              {confirm === r.id ? "Yakin hapus?" : "Hapus"}
            </Button>
          </li>
        ))}
      </ul>
      <div className="flex justify-end gap-2">
        <Button onClick={quick.close}>Tutup</Button>
        <Button variant="primary" onClick={() => quick.add()}>
          <Plus />
          Tambah balasan cepat
        </Button>
      </div>
    </div>
  );
}

function Form({ initial, quick }: { initial: QuickReply; quick: QuickPicker }) {
  const [value, setValue] = useState(initial);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const body = useRef<HTMLTextAreaElement>(null);

  function insertVar(v: string) {
    const el = body.current;
    const start = el?.selectionStart ?? value.body.length;
    const end = el?.selectionEnd ?? value.body.length;
    setValue({ ...value, body: value.body.slice(0, start) + v + value.body.slice(end) });
    requestAnimationFrame(() => {
      el?.focus();
      el?.setSelectionRange(start + v.length, start + v.length);
    });
  }

  async function submit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      await quick.save(value);
      quick.manage();
    } catch (err) {
      setError(errorText(err));
      setBusy(false);
    }
  }

  return (
    <form onSubmit={submit} className="space-y-3">
      <div>
        <Label htmlFor="quick-shortcut">Shortcut (dipanggil dengan /)</Label>
        <Input
          id="quick-shortcut"
          autoFocus
          maxLength={32}
          placeholder="Contoh: salam"
          value={value.shortcut}
          onChange={(e) => setValue({ ...value, shortcut: e.target.value.toLowerCase().replace(/[^a-z0-9-]/g, "") })}
        />
      </div>
      <div>
        <Label htmlFor="quick-body">Isi balasan</Label>
        <Textarea
          id="quick-body"
          ref={body}
          rows={5}
          maxLength={4000}
          placeholder="Halo Kak {nama}, ..."
          value={value.body}
          onChange={(e) => setValue({ ...value, body: e.target.value })}
        />
        <div className="mt-1.5 flex flex-wrap items-center gap-1.5 text-sm text-ink-3">
          Sisipkan:
          {TEMPLATE_VARS.map((v) => (
            <button
              type="button"
              key={v}
              onClick={() => insertVar(v)}
              className="rounded-[4px] border border-line bg-paper px-1.5 font-mono text-ink-2 hover:text-ink"
            >
              {v}
            </button>
          ))}
        </div>
      </div>
      {error && <p className="text-danger">{error}</p>}
      <div className="flex justify-end gap-2">
        <Button type="button" onClick={quick.manage}>
          Batal
        </Button>
        <Button type="submit" variant="primary" disabled={busy || !value.shortcut || !value.body.trim()}>
          Simpan
        </Button>
      </div>
    </form>
  );
}
