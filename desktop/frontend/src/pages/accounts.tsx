import { Plus, RefreshCw } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import { SessionStatus } from "@/components/status";
import { Button } from "@/components/ui/button";
import { Dialog, DialogClose, DialogContent } from "@/components/ui/dialog";
import { Input, Label, NativeSelect } from "@/components/ui/input";
import { api, type Account, type QR } from "@/lib/api";
import { useGuard } from "@/lib/session";
import { formatPhone } from "@/lib/utils";

type Pending = { account: Account; action: "stop" | "logout" | "webhook-on" | "webhook-off" };

const WEBHOOK: Record<string, { label: string; cls: string; title: string }> = {
  on: { label: "Terpasang", cls: "text-accent", title: "Chat nomor ini tercatat sebagai leads." },
  off: { label: "Belum", cls: "text-ink-3", title: "Chat nomor ini belum tercatat. Pasang webhook kalau nomor ini untuk leads." },
  outdated: { label: "Perlu diperbarui", cls: "text-warn", title: "Webhook terpasang dengan alamat/rahasia lama; chat bisa tidak tercatat." },
  unknown: { label: "Tidak diketahui", cls: "text-ink-3", title: "Config sesi tidak bisa dibaca dari WAHA." },
};

const CONFIRM: Record<Pending["action"], { title: (s: string) => string; description: string; button: string }> = {
  logout: {
    title: (s) => `Logout ${s}?`,
    description: "Nomor ini dikeluarkan dari WAHA. Untuk memakainya lagi, kamu harus scan QR ulang dari HP.",
    button: "Logout",
  },
  stop: {
    title: (s) => `Matikan ${s}?`,
    description: "Nomor berhenti menerima dan mengirim pesan sampai dinyalakan lagi. Login WhatsApp tetap tersimpan.",
    button: "Matikan",
  },
  "webhook-on": {
    title: (s) => `Pasang webhook di ${s}?`,
    description:
      "Mulai sekarang chat masuk dan keluar nomor ini tercatat, dan nomor asing yang chat otomatis jadi leads. Pasang hanya di nomor untuk leads. Webhook aplikasi lain di nomor ini tidak diubah. WAHA akan me-restart sesi sebentar (login tetap tersimpan).",
    button: "Pasang webhook",
  },
  "webhook-off": {
    title: (s) => `Lepas webhook dari ${s}?`,
    description: "Chat nomor ini berhenti tercatat di sistem leads. Data yang sudah tercatat tetap ada. WAHA akan me-restart sesi sebentar.",
    button: "Lepas webhook",
  },
};

export function AccountsPage({ onGoServers }: { onGoServers: () => void }) {
  const guard = useGuard();
  const [accounts, setAccounts] = useState<Account[] | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState("");
  const [confirm, setConfirm] = useState<Pending | null>(null);
  const [adding, setAdding] = useState(false);
  const [qrFor, setQrFor] = useState<Account | null>(null);
  const [servers, setServers] = useState<string[] | null>(null);

  const load = useCallback(async () => {
    try {
      const [acc, srv] = await Promise.all([guard(api.Accounts()), guard(api.Servers())]);
      setServers((srv ?? []).map((s) => s.name));
      setAccounts(acc ?? []);
      setError("");
    } catch (e) {
      setError(String(e));
    }
  }, [guard]);

  useEffect(() => {
    load();
  }, [load]);

  async function act(a: Account, action: string) {
    setBusy(a.server + "/" + a.session);
    try {
      if (action === "webhook-on" || action === "webhook-off") {
        await guard(api.SetWebhook(a.server, a.session, action === "webhook-on"));
      } else {
        await guard(api.SessionAction(a.server, a.session, action));
      }
      await load();
    } catch (e) {
      setError(String(e));
    } finally {
      setBusy("");
    }
  }

  return (
    <div className="flex h-full min-w-0 flex-col">
      <header className="flex items-center gap-3 border-b border-line px-4 pt-4 pb-3">
        <h1 className="text-xl font-semibold">Nomor WhatsApp</h1>
        {accounts && (
          <span className="tabular text-ink-3">
            {accounts.filter((a) => a.status === "WORKING").length} dari {accounts.filter((a) => !a.error).length} aktif
          </span>
        )}
        <div className="ml-auto flex gap-2">
          <Button variant="ghost" size="sm" onClick={load}>
            <RefreshCw />
            Muat ulang
          </Button>
          <Button variant="primary" onClick={() => setAdding(true)} disabled={!servers?.length}>
            <Plus />
            Tambah nomor
          </Button>
        </div>
      </header>
      {error && <div className="border-b border-line bg-danger-soft px-4 py-2 text-danger">{error}</div>}

      <div className="min-h-0 flex-1 overflow-y-auto">
        <table className="w-full border-collapse text-left">
          <thead className="sticky top-0 bg-paper text-sm text-ink-3">
            <tr className="border-b border-line">
              <th className="w-28 px-4 py-1.5 font-medium">Server</th>
              <th className="w-32 px-2 py-1.5 font-medium">Sesi</th>
              <th className="px-2 py-1.5 font-medium">Nomor</th>
              <th className="w-36 px-2 py-1.5 font-medium">Status</th>
              <th className="w-[230px] px-2 py-1.5 font-medium">Webhook leads</th>
              <th className="w-[260px] px-4 py-1.5" />
            </tr>
          </thead>
          <tbody>
            {accounts?.map((a) =>
              a.error ? (
                <tr key={a.server} className="border-b border-line/70">
                  <td className="px-4 py-2 font-medium">{a.server}</td>
                  <td colSpan={5} className="px-2 py-2 text-danger">
                    Server tidak bisa dihubungi: {a.error}
                  </td>
                </tr>
              ) : (
                <tr key={a.server + a.session} className="border-b border-line/70">
                  <td className="px-4 py-2 text-ink-2">{a.server}</td>
                  <td className="px-2 py-2 font-medium">{a.session}</td>
                  <td className="px-2 py-2">
                    {a.phone ? (
                      <>
                        <span className="tabular font-mono text-sm">{formatPhone(a.phone)}</span>
                        {a.push_name && <span className="ml-2 text-ink-3">{a.push_name}</span>}
                      </>
                    ) : (
                      <span className="text-ink-3">Belum login</span>
                    )}
                  </td>
                  <td className="px-2 py-2">
                    <SessionStatus status={a.status} />
                  </td>
                  <td className="px-2 py-1.5">
                    <div className="flex items-center gap-2">
                      <span className={WEBHOOK[a.webhook ?? "unknown"].cls} title={WEBHOOK[a.webhook ?? "unknown"].title}>
                        {WEBHOOK[a.webhook ?? "unknown"].label}
                      </span>
                      {a.webhook === "on" ? (
                        <Button size="sm" variant="ghost" disabled={!!busy} onClick={() => setConfirm({ account: a, action: "webhook-off" })}>
                          Lepas
                        </Button>
                      ) : a.webhook !== "unknown" ? (
                        <Button size="sm" disabled={!!busy} onClick={() => setConfirm({ account: a, action: "webhook-on" })}>
                          {a.webhook === "outdated" ? "Perbarui" : "Pasang"}
                        </Button>
                      ) : null}
                    </div>
                  </td>
                  <td className="px-4 py-1.5">
                    <div className="flex justify-end gap-1">
                      {a.status === "SCAN_QR_CODE" && (
                        <Button size="sm" variant="primary" onClick={() => setQrFor(a)}>
                          Scan QR
                        </Button>
                      )}
                      {a.status === "STOPPED" ? (
                        <Button size="sm" disabled={!!busy} onClick={() => act(a, "start")}>
                          Nyalakan
                        </Button>
                      ) : (
                        <Button size="sm" disabled={!!busy} onClick={() => act(a, "restart")}>
                          Restart
                        </Button>
                      )}
                      {a.status !== "STOPPED" && (
                        <Button size="sm" variant="ghost" disabled={!!busy} onClick={() => setConfirm({ account: a, action: "stop" })}>
                          Matikan
                        </Button>
                      )}
                      <Button
                        size="sm"
                        variant="ghost"
                        className="text-danger hover:text-danger"
                        disabled={!!busy}
                        onClick={() => setConfirm({ account: a, action: "logout" })}
                      >
                        Logout
                      </Button>
                    </div>
                  </td>
                </tr>
              ),
            )}
          </tbody>
        </table>
        {servers && servers.length === 0 ? (
          <div className="px-4 py-10 text-center text-ink-2">
            Belum ada server WAHA.{" "}
            <button className="font-medium text-accent underline underline-offset-2" onClick={onGoServers}>
              Tambahkan server dulu
            </button>
            , baru nomor WhatsApp bisa disambungkan.
          </div>
        ) : (
          accounts &&
          accounts.length === 0 && (
            <div className="px-4 py-10 text-center text-ink-3">Belum ada nomor. Klik Tambah nomor untuk menyambungkan WhatsApp.</div>
          )
        )}
      </div>

      <Dialog open={!!confirm} onOpenChange={(o) => !o && setConfirm(null)}>
        {confirm && (
          <DialogContent
            title={CONFIRM[confirm.action].title(confirm.account.session)}
            description={CONFIRM[confirm.action].description}
          >
            <div className="flex justify-end gap-2">
              <DialogClose asChild>
                <Button>Batal</Button>
              </DialogClose>
              <Button
                variant={confirm.action === "webhook-on" ? "primary" : "danger"}
                onClick={() => {
                  act(confirm.account, confirm.action);
                  setConfirm(null);
                }}
              >
                {CONFIRM[confirm.action].button}
              </Button>
            </div>
          </DialogContent>
        )}
      </Dialog>

      <AddSessionDialog
        open={adding}
        servers={servers ?? []}
        onClose={() => setAdding(false)}
        onCreated={(a) => {
          setAdding(false);
          load();
          setQrFor(a);
        }}
      />
      <QRDialog account={qrFor} onClose={() => (setQrFor(null), load())} />
    </div>
  );
}

function AddSessionDialog({
  open,
  servers,
  onClose,
  onCreated,
}: {
  open: boolean;
  servers: string[];
  onClose: () => void;
  onCreated: (a: Account) => void;
}) {
  const guard = useGuard();
  const [server, setServer] = useState("");
  const [name, setName] = useState("");
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    if (open) {
      setServer(servers[0] ?? "");
      setName("");
      setError("");
    }
  }, [open, servers]);

  const valid = /^[a-z0-9_-]{1,40}$/.test(name);

  return (
    <Dialog open={open} onOpenChange={(o) => !o && onClose()}>
      <DialogContent title="Tambah nomor" description="Sesi baru dibuat di WAHA, lalu QR muncul untuk discan dari HP.">
        <form
          className="space-y-3"
          onSubmit={async (e) => {
            e.preventDefault();
            setSaving(true);
            setError("");
            try {
              await guard(api.CreateSession(server, name));
              onCreated({ server, session: name, status: "SCAN_QR_CODE", phone: "", push_name: "", error: "" });
            } catch (err) {
              setError(String(err));
            } finally {
              setSaving(false);
            }
          }}
        >
          <div className="grid grid-cols-[120px_1fr] gap-3">
            <div>
              <Label htmlFor="srv">Server</Label>
              <NativeSelect id="srv" value={server} onChange={(e) => setServer(e.target.value)}>
                {servers.map((s) => (
                  <option key={s}>{s}</option>
                ))}
              </NativeSelect>
            </div>
            <div>
              <Label htmlFor="sname">Nama sesi</Label>
              <Input
                id="sname"
                autoFocus
                placeholder="nomor4"
                value={name}
                onChange={(e) => setName(e.target.value.toLowerCase())}
              />
            </div>
          </div>
          <p className="text-sm text-ink-3">Huruf kecil, angka, tanda - atau _. Nama ini dipakai saat minta Claude membaca atau mengirim.</p>
          {error && <p className="text-danger">{error}</p>}
          <div className="flex justify-end gap-2 pt-1">
            <DialogClose asChild>
              <Button type="button">Batal</Button>
            </DialogClose>
            <Button variant="primary" type="submit" disabled={!valid || !server || saving}>
              {saving ? "Membuat…" : "Buat dan tampilkan QR"}
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  );
}

/** Menampilkan QR dan menyegarkannya tiap 5 detik sampai nomor aktif. */
function QRDialog({ account, onClose }: { account: Account | null; onClose: () => void }) {
  const guard = useGuard();
  const [qr, setQr] = useState<QR | null>(null);
  const [status, setStatus] = useState("");
  const [error, setError] = useState("");

  useEffect(() => {
    if (!account) return;
    let alive = true;
    setQr(null);
    setStatus("");
    setError("");
    const tick = async () => {
      try {
        const list = await guard(api.Accounts());
        const me = list?.find((a) => a.server === account.server && a.session === account.session);
        if (!alive) return;
        setStatus(me?.status ?? "");
        if (me?.status === "WORKING") return;
        const q = await guard(api.QR(account.server, account.session));
        if (alive) {
          setQr(q);
          setError("");
        }
      } catch (e) {
        if (alive) setError(String(e));
      }
    };
    tick();
    const t = setInterval(tick, 5000);
    return () => {
      alive = false;
      clearInterval(t);
    };
  }, [account, guard]);

  return (
    <Dialog open={!!account} onOpenChange={(o) => !o && onClose()}>
      {account && (
        <DialogContent
          title={`Scan QR · ${account.session}`}
          description="Di HP: WhatsApp › Perangkat tertaut › Tautkan perangkat, lalu arahkan kamera ke QR ini."
        >
          <div className="flex h-[260px] items-center justify-center rounded-md border border-line bg-white">
            {status === "WORKING" ? (
              <p className="font-medium text-st-minat">Tersambung. Nomor ini sudah aktif.</p>
            ) : qr ? (
              <img alt="QR WhatsApp" className="size-[240px] [image-rendering:pixelated]" src={`data:${qr.mimetype};base64,${qr.data}`} />
            ) : (
              <p className="text-ink-3">{error || "Menunggu QR dari WAHA…"}</p>
            )}
          </div>
          {qr && status !== "WORKING" && <p className="mt-2 text-sm text-ink-3">QR diperbarui otomatis tiap 5 detik.</p>}
          {error && qr && <p className="mt-2 text-sm text-danger">{error}</p>}
          <div className="mt-4 flex justify-end">
            <DialogClose asChild>
              <Button variant={status === "WORKING" ? "primary" : "secondary"}>{status === "WORKING" ? "Selesai" : "Tutup"}</Button>
            </DialogClose>
          </div>
        </DialogContent>
      )}
    </Dialog>
  );
}
