import { useCallback, useEffect, useState } from "react";
import { Button } from "@/components/ui/button";
import { Input, Label, NativeSelect } from "@/components/ui/input";
import { accountLabel, useAccounts } from "@/lib/accounts";
import { api, errorText, type RecapConfig, type RecapGroup, type RecapStatus } from "@/lib/api";
import { useGuard } from "@/lib/session";

const time = (iso: string) =>
  new Date(iso).toLocaleString("id-ID", { timeZone: "Asia/Jakarta", day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });
const key = (server: string, session: string) => `${server}/${session}`;

export function RecapPage() {
  const guard = useGuard();
  const accounts = useAccounts();
  const [st, setSt] = useState<RecapStatus | null>(null);
  const [cfg, setCfg] = useState<RecapConfig | null>(null);
  const [preview, setPreview] = useState("");
  const [groups, setGroups] = useState<RecapGroup[] | null>(null);
  const [warnings, setWarnings] = useState<string[]>([]);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  const apply = useCallback((s: RecapStatus) => {
    setSt(s);
    setCfg(structuredClone(s.config));
  }, []);
  useEffect(() => {
    guard(api.RecapStatus())
      .then(apply)
      .catch((e) => setError(errorText(e)));
  }, [guard, apply]);

  const loadGroups = useCallback(() => {
    setGroups(null);
    guard(api.RecapGroups())
      .then((r) => {
        setGroups(r.groups ?? []);
        setWarnings(r.warnings ?? []);
      })
      .catch((e) => {
        setGroups([]);
        setWarnings([errorText(e)]);
      });
  }, [guard]);
  useEffect(loadGroups, [loadGroups]);

  async function run(action: () => Promise<void>) {
    setBusy(true);
    setError("");
    try {
      await action();
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  }

  if (!cfg || !st) {
    return <div className="p-4 text-ink-3">{error || "Memuat…"}</div>;
  }

  // Server kosong (pengaturan bawaan) berarti satu-satunya server.
  const same = (server: string, session: string, a: { server: string; session?: string }) =>
    a.session === session && (server === "" || a.server === server);
  const numbers = accounts.filter((a) => a.session);
  const main = numbers.find((a) => same(cfg.server, cfg.session, a));
  const mainValue = main ? key(main.server, main.session!) : cfg.session ? key(cfg.server, cfg.session) : "";
  // Nomor kirim atau cadangan berubah bisa mengubah daftar grup.
  const save = (next: RecapConfig) =>
    run(async () => {
      apply(await guard(api.SetRecap(next)));
      loadGroups();
    });
  // Grup terpilih yang tidak ada di daftar (mis. nomornya sedang mati) tetap tampil.
  const rows: RecapGroup[] = [
    ...(groups ?? []),
    ...(groups ? cfg.chat_ids.filter((id) => !groups.some((g) => g.id === id)).map((id) => ({ id, name: "", sessions: [] })) : []),
  ];
  const groupName = (id: string) => groups?.find((g) => g.id === id)?.name || id;
  const toggleGroup = (id: string) =>
    setCfg({ ...cfg, chat_ids: cfg.chat_ids.includes(id) ? cfg.chat_ids.filter((c) => c !== id) : [...cfg.chat_ids, id] });

  return (
    <div className="flex h-full min-w-0 flex-col">
      <header className="flex items-center gap-3 border-b border-line px-4 pt-4 pb-3">
        <h1 className="text-xl font-semibold">Rekap grup</h1>
        <span className={st.config.enabled ? "font-medium text-accent" : "text-ink-3"}>{st.config.enabled ? "● Menyala" : "Mati"}</span>
      </header>
      <div className="min-h-0 flex-1 overflow-y-auto p-4">
        <div className="max-w-[760px] space-y-4">
          <p className="text-sm text-ink-3">
            Tiap jam, di jam aktif (WIB), satu pesan rekap leads dikirim ke tiap grup yang dipilih. Hanya nomor pengirim atau cadangan yang menjadi anggota grup yang bisa mengirim ke sana.
          </p>
          <div>
            <Label htmlFor="rc-main">Nomor pengirim</Label>
            <NativeSelect
              id="rc-main"
              value={mainValue}
              onChange={(e) => {
                const i = e.target.value.indexOf("/");
                setCfg({ ...cfg, server: e.target.value.slice(0, i), session: e.target.value.slice(i + 1) });
              }}
            >
              {!main && <option value={mainValue}>{cfg.session || "Pilih nomor"}</option>}
              {numbers.map((a) => (
                <option key={key(a.server, a.session!)} value={key(a.server, a.session!)}>
                  {accountLabel(accounts, a.server, a.session!)} ({a.session})
                </option>
              ))}
            </NativeSelect>
          </div>
          <div>
            <Label>Cadangan (dicoba berurutan kalau nomor utama mati)</Label>
            <ol className="space-y-1">
              {cfg.backups.map((b, i) => (
                <li key={key(b.Server, b.Session)} className="flex items-center gap-2">
                  <span>
                    {i + 1}. {b.Session}
                  </span>
                  <Button size="sm" variant="ghost" onClick={() => setCfg({ ...cfg, backups: cfg.backups.filter((_, j) => j !== i) })}>
                    Hapus
                  </Button>
                </li>
              ))}
            </ol>
            <NativeSelect
              aria-label="Tambah cadangan"
              value=""
              onChange={(e) => {
                const a = numbers.find((n) => key(n.server, n.session!) === e.target.value);
                if (a) setCfg({ ...cfg, backups: [...cfg.backups, { Server: a.server, Session: a.session! }] });
              }}
            >
              <option value="">Tambah cadangan…</option>
              {numbers
                .filter((a) => key(a.server, a.session!) !== mainValue && !cfg.backups.some((b) => same(b.Server, b.Session, a)))
                .map((a) => (
                  <option key={key(a.server, a.session!)} value={key(a.server, a.session!)}>
                    {accountLabel(accounts, a.server, a.session!)} ({a.session})
                  </option>
                ))}
            </NativeSelect>
          </div>
          <fieldset>
            <legend className="text-sm text-ink-2">Grup tujuan ({cfg.chat_ids.length} dipilih)</legend>
            {groups === null ? (
              <p className="text-sm text-ink-3">Memuat daftar grup…</p>
            ) : (
              <div className="max-h-64 space-y-1 overflow-y-auto rounded-[7px] border border-line p-2">
                {rows.length === 0 && <p className="text-sm text-ink-3">Belum ada grup yang terbaca.</p>}
                {rows.map((g) => (
                  <label key={g.id} className="flex items-center gap-2">
                    <input type="checkbox" checked={cfg.chat_ids.includes(g.id)} onChange={() => toggleGroup(g.id)} />
                    <span className="truncate">{g.name || g.id}</span>
                    <span className="ml-auto text-sm text-ink-3">{g.sessions.map((s) => s.Session).join(", ") || "tidak terbaca"}</span>
                  </label>
                ))}
              </div>
            )}
            {warnings.map((w) => (
              <p key={w} className="text-sm text-warn">
                {w}
              </p>
            ))}
          </fieldset>
          <div className="grid grid-cols-[110px_110px] gap-2">
            <div>
              <Label htmlFor="rc-start">Mulai (jam)</Label>
              <Input id="rc-start" type="number" min={0} max={23} value={cfg.start_hour} onChange={(e) => setCfg({ ...cfg, start_hour: Number(e.target.value) })} />
            </div>
            <div>
              <Label htmlFor="rc-end">Selesai (jam)</Label>
              <Input id="rc-end" type="number" min={1} max={24} value={cfg.end_hour} onChange={(e) => setCfg({ ...cfg, end_hour: Number(e.target.value) })} />
            </div>
          </div>
          <div className="flex gap-2">
            <Button disabled={busy} onClick={() => save(cfg)}>
              Simpan
            </Button>
            <Button variant={st.config.enabled ? "danger-outline" : "primary"} disabled={busy} onClick={() => save({ ...cfg, enabled: !st.config.enabled })}>
              {st.config.enabled ? "Matikan rekap" : "Nyalakan rekap"}
            </Button>
            <Button variant="ghost" disabled={busy} onClick={() => run(async () => setPreview((await guard(api.RecapPreview())).text))}>
              Lihat pratinjau
            </Button>
          </div>
          {error && <p className="text-sm text-danger">{error}</p>}
          {preview && <pre className="rounded-[7px] border border-line p-3 text-sm whitespace-pre-wrap">{preview}</pre>}

          <div>
            <h2 className="mb-1 font-semibold">Log kiriman</h2>
            {st.history.length === 0 ? (
              <p className="text-sm text-ink-3">Belum ada kiriman.</p>
            ) : (
              <ol className="space-y-1 text-sm">
                {st.history.map((h) => (
                  <li key={h.id} className="flex gap-2">
                    <span className="tabular w-28 shrink-0 text-ink-3">{time(h.at)}</span>
                    <span className="w-44 shrink-0 truncate">{h.session || "-"}</span>
                    <span className="w-44 shrink-0 truncate">{groupName(h.chat_id)}</span>
                    <span className={h.ok ? "text-accent" : "text-warn"}>{h.ok ? "terkirim" : h.error}</span>
                  </li>
                ))}
              </ol>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}
