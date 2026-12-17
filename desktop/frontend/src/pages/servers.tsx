import { Plus } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import { Button } from "@/components/ui/button";
import { Dialog, DialogClose, DialogContent } from "@/components/ui/dialog";
import { Input, Label } from "@/components/ui/input";
import { api, UNREACHABLE, type ServerInfo, type ServerInput } from "@/lib/api";
import { useGuard } from "@/lib/session";
import { relativeTime } from "@/lib/utils";

/** Halaman pengaturan server WAHA: tambah, ubah alamat/API key, hapus. */
export function ServersPage({ onChanged }: { onChanged: () => void }) {
  const guard = useGuard();
  const [servers, setServers] = useState<ServerInfo[] | null>(null);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [editing, setEditing] = useState<ServerInfo | "new" | null>(null);
  const [deleting, setDeleting] = useState<ServerInfo | null>(null);

  const load = useCallback(async () => {
    try {
      setServers((await guard(api.Servers())) ?? []);
      setError("");
    } catch (e) {
      setError(String(e));
    }
  }, [guard]);

  useEffect(() => {
    load();
  }, [load]);

  return (
    <div className="flex h-full min-w-0 flex-col">
      <header className="flex items-center gap-3 border-b border-line px-4 pt-4 pb-3">
        <h1 className="text-xl font-semibold">Server WAHA</h1>
        {servers && <span className="tabular text-ink-3">{servers.length} server</span>}
        <Button className="ml-auto" variant={servers?.length ? "secondary" : "primary"} onClick={() => setEditing("new")}>
          <Plus />
          Tambah server
        </Button>
      </header>
      {notice && (
        <div className="flex items-center border-b border-line bg-accent-soft px-4 py-2">
          <span className="flex-1">{notice}</span>
          <Button size="sm" variant="ghost" onClick={() => setNotice("")}>
            Tutup
          </Button>
        </div>
      )}
      {error && <div className="border-b border-line bg-danger-soft px-4 py-2 text-danger">{error}</div>}

      <div className="min-h-0 flex-1 overflow-y-auto">
        {servers && servers.length === 0 ? (
          <div className="mx-auto max-w-md px-4 py-16 text-center">
            <p className="text-lg font-medium">Belum ada server WAHA</p>
            <p className="mt-1 text-ink-2">
              Tambahkan server WAHA tempat nomor-nomor WhatsApp kamu tersambung. Mulai dari satu server dulu; server lain bisa
              ditambah kapan saja.
            </p>
            <Button className="mt-4" variant="primary" onClick={() => setEditing("new")}>
              <Plus />
              Tambah server pertama
            </Button>
          </div>
        ) : (
          <table className="w-full border-collapse text-left">
            <thead className="sticky top-0 bg-paper text-sm text-ink-3">
              <tr className="border-b border-line">
                <th className="w-36 px-4 py-1.5 font-medium">Nama</th>
                <th className="px-2 py-1.5 font-medium">Alamat</th>
                <th className="w-32 px-2 py-1.5 font-medium">API key</th>
                <th className="w-36 px-2 py-1.5 font-medium">Ditambahkan</th>
                <th className="w-40 px-4 py-1.5" />
              </tr>
            </thead>
            <tbody>
              {servers?.map((s) => (
                <tr key={s.name} className="border-b border-line/70">
                  <td className="px-4 py-2 font-medium">{s.name}</td>
                  <td className="selectable truncate px-2 py-2 font-mono text-sm">{s.url}</td>
                  <td className="px-2 py-2 font-mono text-sm text-ink-2">{s.has_api_key ? s.api_key_hint : <span className="font-sans text-ink-3">Tanpa key</span>}</td>
                  <td className="px-2 py-2 text-ink-2">{relativeTime(s.created_at)}</td>
                  <td className="px-4 py-1.5">
                    <div className="flex justify-end gap-1">
                      <Button size="sm" onClick={() => setEditing(s)}>
                        Ubah
                      </Button>
                      <Button size="sm" variant="ghost" className="text-danger hover:text-danger" onClick={() => setDeleting(s)}>
                        Hapus
                      </Button>
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
        {servers && servers.length > 0 && !servers[0].webhook && (
          <p className="px-4 py-3 text-warn">
            PUBLIC_URL di backend belum diisi, jadi nomor baru tidak dipasangi webhook dan chat masuk tidak tercatat.
          </p>
        )}
      </div>

      <ServerDialog
        target={editing}
        onClose={() => setEditing(null)}
        onSaved={(msg) => {
          setEditing(null);
          setNotice(msg);
          load();
          onChanged();
        }}
      />

      <Dialog open={!!deleting} onOpenChange={(o) => !o && setDeleting(null)}>
        {deleting && (
          <DialogContent
            title={`Hapus server ${deleting.name}?`}
            description="Server ini dilepas dari sistem leads. WAHA-nya sendiri dan nomor-nomor di dalamnya tidak diubah, dan leads serta riwayat chat tetap tersimpan. Chat baru dari server ini tidak akan tercatat lagi."
          >
            <div className="flex justify-end gap-2">
              <DialogClose asChild>
                <Button>Batal</Button>
              </DialogClose>
              <Button
                variant="danger"
                onClick={async () => {
                  const name = deleting.name;
                  setDeleting(null);
                  try {
                    await guard(api.DeleteServer(name));
                    setNotice(`Server ${name} dihapus.`);
                    load();
                    onChanged();
                  } catch (e) {
                    setError(String(e));
                  }
                }}
              >
                Hapus server
              </Button>
            </div>
          </DialogContent>
        )}
      </Dialog>
    </div>
  );
}

function ServerDialog({
  target,
  onClose,
  onSaved,
}: {
  target: ServerInfo | "new" | null;
  onClose: () => void;
  onSaved: (message: string) => void;
}) {
  const guard = useGuard();
  const isNew = target === "new";
  const [name, setName] = useState("");
  const [url, setUrl] = useState("");
  const [key, setKey] = useState("");
  const [changeKey, setChangeKey] = useState(false);
  const [error, setError] = useState("");
  const [unreachable, setUnreachable] = useState(false);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    if (!target) return;
    setName(target === "new" ? "" : target.name);
    setUrl(target === "new" ? "" : target.url);
    setKey("");
    setChangeKey(target === "new");
    setError("");
    setUnreachable(false);
  }, [target]);

  const nameOK = /^[a-z0-9-]{1,30}$/.test(name);

  async function submit(force: boolean) {
    setSaving(true);
    setError("");
    setUnreachable(false);
    const input: ServerInput = { url: url.trim(), force, api_key: changeKey ? key.trim() : null };
    try {
      const res = isNew
        ? await guard(api.AddServer({ ...input, name }))
        : await guard(api.UpdateServer((target as ServerInfo).name, input));
      const what = isNew ? `Server ${res.server.name} ditambahkan` : `Server ${res.server.name} diperbarui`;
      onSaved(force ? `${what} tanpa tes koneksi. Cek lagi alamat dan API key-nya kalau nomor tidak muncul.` : `${what}. Terhubung, ${res.sessions} sesi ditemukan.`);
    } catch (e) {
      const msg = String(e);
      if (msg.startsWith(UNREACHABLE)) {
        setUnreachable(true);
        setError(msg.slice(UNREACHABLE.length));
      } else {
        setError(msg);
      }
    } finally {
      setSaving(false);
    }
  }

  return (
    <Dialog open={!!target} onOpenChange={(o) => !o && onClose()}>
      {target && (
        <DialogContent
          className="w-[460px]"
          title={isNew ? "Tambah server WAHA" : `Ubah server ${(target as ServerInfo).name}`}
          description="Koneksinya dites dulu sebelum disimpan."
        >
          <form
            className="space-y-3"
            onSubmit={(e) => {
              e.preventDefault();
              submit(false);
            }}
          >
            {isNew && (
              <div>
                <Label htmlFor="sv-name">Nama</Label>
                <Input id="sv-name" autoFocus placeholder="vps1" value={name} onChange={(e) => setName(e.target.value.toLowerCase())} />
                <p className="mt-1 text-sm text-ink-3">Huruf kecil, angka, tanda -. Tidak bisa diganti nanti karena dipakai di alamat webhook.</p>
              </div>
            )}
            <div>
              <Label htmlFor="sv-url">Alamat WAHA</Label>
              <Input
                id="sv-url"
                autoFocus={!isNew}
                className="font-mono text-sm"
                placeholder="http://waha:3000"
                value={url}
                onChange={(e) => setUrl(e.target.value)}
              />
              <p className="mt-1 text-sm text-ink-3">Alamat yang bisa dijangkau dari server backend, bukan dari laptop ini.</p>
            </div>
            <div>
              <Label htmlFor="sv-key">API key</Label>
              {changeKey ? (
                <Input
                  id="sv-key"
                  type="password"
                  autoComplete="off"
                  placeholder={isNew ? "Kosongkan kalau WAHA tanpa API key" : "API key baru"}
                  value={key}
                  onChange={(e) => setKey(e.target.value)}
                />
              ) : (
                <div className="flex h-8 items-center gap-2">
                  <span className="font-mono text-sm text-ink-2">
                    {(target as ServerInfo).has_api_key ? (target as ServerInfo).api_key_hint : "Tanpa key"}
                  </span>
                  <Button type="button" size="sm" variant="ghost" onClick={() => setChangeKey(true)}>
                    Ganti API key
                  </Button>
                </div>
              )}
            </div>
            {error && (
              <div className="rounded-md bg-danger-soft px-3 py-2 text-danger">
                {error}
                {unreachable && (
                  <p className="mt-1 text-ink-2">
                    Cek alamat dan API key-nya. Kalau WAHA memang belum menyala, kamu tetap bisa menyimpannya sekarang.
                  </p>
                )}
              </div>
            )}
            <div className="flex justify-end gap-2 pt-1">
              <DialogClose asChild>
                <Button type="button">Batal</Button>
              </DialogClose>
              {unreachable && (
                <Button type="button" variant="danger-outline" disabled={saving} onClick={() => submit(true)}>
                  Simpan tanpa tes
                </Button>
              )}
              <Button variant="primary" type="submit" disabled={saving || !url.trim() || (isNew && !nameOK)}>
                {saving ? "Mengetes…" : "Tes dan simpan"}
              </Button>
            </div>
          </form>
        </DialogContent>
      )}
    </Dialog>
  );
}
