import { RefreshCw } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import { Button } from "@/components/ui/button";
import { Dialog, DialogClose, DialogContent } from "@/components/ui/dialog";
import { Input, Label, NativeSelect } from "@/components/ui/input";
import { accountLabel, useAccounts } from "@/lib/accounts";
import { WA_CHECKS, api, type AutoSendConfig, type AutoSendNumber, type AutoSendStatus, type CheckReport, type Lead, type Template } from "@/lib/api";
import { LabelFilterSelect, useLabels } from "@/lib/labels";
import { useGuard } from "@/lib/session";
import { formatPhone } from "@/lib/utils";

const time = (iso?: string) =>
  iso ? new Date(iso).toLocaleString("id-ID", { timeZone: "Asia/Jakarta", day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" }) : "-";
const key = (server: string, session: string) => `${server}/${session}`;

function Card({ title, desc, children }: { title: string; desc?: string; children: React.ReactNode }) {
  return (
    <section className="rounded-[7px] border border-line bg-surface p-4">
      <h2 className="font-semibold">{title}</h2>
      {desc && <p className="mt-0.5 mb-3 text-sm text-ink-3">{desc}</p>}
      {children}
    </section>
  );
}

export function AutoSendPage() {
  const guard = useGuard();
  const accounts = useAccounts();
  const [st, setSt] = useState<AutoSendStatus | null>(null);
  const [cfg, setCfg] = useState<AutoSendConfig | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [confirmOn, setConfirmOn] = useState(false);

  const load = useCallback(
    () =>
      guard(api.AutoSendStatus())
        .then((s) => {
          setSt(s);
          setCfg(structuredClone(s.config));
        })
        .catch((e) => setError(String(e))),
    [guard],
  );
  useEffect(() => {
    load();
    const t = setInterval(() => guard(api.AutoSendStatus()).then(setSt).catch(() => {}), 30_000);
    return () => clearInterval(t);
  }, [load, guard]);

  async function save(next: AutoSendConfig) {
    setBusy(true);
    setError("");
    try {
      const s = await guard(api.SetAutoSend(next));
      setSt(s);
      setCfg(structuredClone(s.config));
    } catch (e) {
      setError(String(e));
    } finally {
      setBusy(false);
    }
  }

  if (!cfg || !st) {
    return <div className="p-4 text-ink-3">{error || "Memuat…"}</div>;
  }
  const working = accounts.filter((a) => a.status === "WORKING");
  const selected = new Set(cfg.numbers.map((n) => key(n.Server, n.Session)));
  const toggle = (server: string, session: string) => {
    const k = key(server, session);
    setCfg({
      ...cfg,
      numbers: selected.has(k) ? cfg.numbers.filter((n) => key(n.Server, n.Session) !== k) : [...cfg.numbers, { Server: server, Session: session }],
    });
  };
  const dirty = JSON.stringify(cfg) !== JSON.stringify(st.config);
  const gapMin = Math.max(cfg.interval_minutes, 60);
  const gapMax = cfg.interval_max_minutes > gapMin ? cfg.interval_max_minutes : gapMin;
  // Tiap nomor boleh punya jeda & jam sendiri, jadi perkiraannya dijumlahkan
  // per nomor, bukan dikali jumlah nomor. Jeda diacak, jadi pakai rata-rata.
  const planOf = (n: AutoSendNumber) => {
    const lo = Math.max(n.interval_minutes || cfg.interval_minutes, 60);
    let hi = n.interval_max_minutes || (n.interval_minutes ? 0 : cfg.interval_max_minutes);
    if (hi < lo) hi = lo;
    return {
      lo,
      hi,
      start: n.start_hour ?? cfg.start_hour,
      end: n.end_hour ?? cfg.end_hour,
      custom: !!(n.interval_minutes || n.interval_max_minutes || n.start_hour != null || n.end_hour != null),
    };
  };
  const perDay = cfg.numbers.reduce((sum, n) => {
    const p = planOf(n);
    return sum + Math.max(p.end - p.start, 0) * (60 / ((p.lo + p.hi) / 2));
  }, 0);
  const perHour = cfg.numbers.reduce((sum, n) => {
    const p = planOf(n);
    return sum + 60 / ((p.lo + p.hi) / 2);
  }, 0);

  // Ubah satu field override; kosong berarti kembali ikut pengaturan umum.
  const setNum = (k: string, patch: Partial<AutoSendNumber>) =>
    setCfg({ ...cfg, numbers: cfg.numbers.map((n) => (key(n.Server, n.Session) === k ? { ...n, ...patch } : n)) });
  // Salin pengaturan satu nomor ke semua nomor terpilih lainnya.
  const copyTo = (from: AutoSendNumber) =>
    setCfg({
      ...cfg,
      numbers: cfg.numbers.map((n) =>
        key(n.Server, n.Session) === key(from.Server, from.Session)
          ? n
          : {
              ...n,
              interval_minutes: from.interval_minutes,
              interval_max_minutes: from.interval_max_minutes,
              start_hour: from.start_hour,
              end_hour: from.end_hour,
            },
      ),
    });

  return (
    <div className="flex h-full min-w-0 flex-col">
      <header className="flex items-center gap-3 border-b border-line px-4 pt-4 pb-3">
        <h1 className="text-xl font-semibold">Auto kirim</h1>
        <span className={st.active ? "font-medium text-accent" : "text-ink-3"}>
          {st.config.enabled ? (st.active ? "● Berjalan" : "Menyala, di luar jam aktif") : "Mati"}
        </span>
        <span className="text-ink-3">· {st.queued} leads di antrian</span>
        <Button className="ml-auto" variant="ghost" onClick={load}>
          <RefreshCw />
          Muat ulang
        </Button>
      </header>
      <div className="min-h-0 flex-1 space-y-4 overflow-y-auto p-4">
        <div className="max-w-[1100px] space-y-4">
          <Card
            title="Pengaturan rotator"
            desc="Sistem mengirim pesan antrian bergiliran dari nomor yang dipilih. Tiap nomor paling cepat satu pesan per jeda, hanya di jam aktif (WIB)."
          >
            <Label>Nomor pengirim</Label>
            <div className="mb-3 space-y-1">
              {working.length === 0 && <p className="text-sm text-ink-3">Belum ada nomor yang aktif.</p>}
              {working.map((a) => (
                <label key={key(a.server, a.session)} className="flex items-center gap-2">
                  <input type="checkbox" checked={selected.has(key(a.server, a.session))} onChange={() => toggle(a.server, a.session)} />
                  <span>{accountLabel(accounts, a.server, a.session)}</span>
                  <span className="text-sm text-ink-3">{a.session}</span>
                  {a.webhook && a.webhook !== "on" && <span className="text-sm text-warn">webhook belum terpasang</span>}
                </label>
              ))}
              {cfg.numbers
                .filter((n) => !working.some((a) => key(a.server, a.session) === key(n.Server, n.Session)))
                .map((n) => (
                  <label key={key(n.Server, n.Session)} className="flex items-center gap-2 text-ink-3">
                    <input type="checkbox" checked onChange={() => toggle(n.Server, n.Session)} />
                    {n.Session} (tidak aktif, dilewati)
                  </label>
                ))}
            </div>
            <Label>Pengaturan umum</Label>
            <p className="mb-1 text-sm text-ink-3">Dipakai nomor yang tidak mengatur sendiri di bawah.</p>
            <div className="grid max-w-[620px] grid-cols-4 gap-2">
              <div>
                <Label htmlFor="as-int">Jeda min (menit)</Label>
                <Input
                  id="as-int"
                  type="number"
                  min={60}
                  value={cfg.interval_minutes}
                  onChange={(e) => setCfg({ ...cfg, interval_minutes: Number(e.target.value) })}
                />
              </div>
              <div>
                <Label htmlFor="as-intmax">Jeda maks (menit)</Label>
                <Input
                  id="as-intmax"
                  type="number"
                  min={0}
                  value={cfg.interval_max_minutes}
                  onChange={(e) => setCfg({ ...cfg, interval_max_minutes: Number(e.target.value) })}
                />
              </div>
              <div>
                <Label htmlFor="as-start">Mulai (jam)</Label>
                <Input id="as-start" type="number" min={0} max={23} value={cfg.start_hour} onChange={(e) => setCfg({ ...cfg, start_hour: Number(e.target.value) })} />
              </div>
              <div>
                <Label htmlFor="as-end">Selesai (jam)</Label>
                <Input id="as-end" type="number" min={1} max={24} value={cfg.end_hour} onChange={(e) => setCfg({ ...cfg, end_hour: Number(e.target.value) })} />
              </div>
            </div>
            {cfg.numbers.length > 0 && (
              <div className="mt-3">
                <Label>Pengaturan per nomor</Label>
                <p className="mb-1 text-sm text-ink-3">Kosongkan kolomnya untuk ikut pengaturan umum.</p>
                <table className="w-full text-left">
                  <thead className="text-sm text-ink-3">
                    <tr>
                      <th className="py-1 font-normal">Nomor</th>
                      <th className="py-1 font-normal">Jeda min</th>
                      <th className="py-1 font-normal">Jeda maks</th>
                      <th className="py-1 font-normal">Mulai</th>
                      <th className="py-1 font-normal">Selesai</th>
                      <th />
                    </tr>
                  </thead>
                  <tbody>
                    {cfg.numbers.map((n) => {
                      const k = key(n.Server, n.Session);
                      const p = planOf(n);
                      const cell = (field: keyof AutoSendNumber, val: number | null | undefined, hint: number, min: number, max?: number) => (
                        <td className="py-1 pr-2">
                          <Input
                            type="number"
                            min={min}
                            max={max}
                            className="w-[72px]"
                            aria-label={`${field} ${n.Session}`}
                            value={val ?? ""}
                            placeholder={String(hint)}
                            onChange={(e) => setNum(k, { [field]: e.target.value === "" ? undefined : Number(e.target.value) })}
                          />
                        </td>
                      );
                      return (
                        <tr key={k} className="border-t border-line align-top">
                          <td className="min-w-0 py-1 pr-2">
                            <div className="truncate">{accountLabel(accounts, n.Server, n.Session) || n.Session}</div>
                            <div className="text-sm text-ink-3">
                              {p.custom ? `${p.lo}${p.hi > p.lo ? `-${p.hi}` : ""} mnt · jam ${p.start}-${p.end}` : "ikut pengaturan umum"}
                            </div>
                          </td>
                          {cell("interval_minutes", n.interval_minutes, gapMin, 60)}
                          {cell("interval_max_minutes", n.interval_max_minutes, gapMax, 0)}
                          {cell("start_hour", n.start_hour, cfg.start_hour, 0, 23)}
                          {cell("end_hour", n.end_hour, cfg.end_hour, 1, 24)}
                          <td className="py-1">
                            <Button
                              size="sm"
                              variant="ghost"
                              disabled={cfg.numbers.length < 2}
                              title="Salin jeda dan jam nomor ini ke semua nomor lain yang dipilih"
                              onClick={() => copyTo(n)}
                            >
                              Salin ke lainnya
                            </Button>
                          </td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              </div>
            )}

            <p className="mt-2 text-sm text-ink-3">
              Perkiraan: ±{perHour.toFixed(1)} pesan/jam total ({cfg.numbers.length} nomor), ±{Math.round(perDay)} pesan/hari, dihitung dari jeda dan
              jam aktif tiap nomor. Jeda minimal 60 menit demi keamanan nomor.
            </p>
            <p className="mt-1 text-sm text-ink-3">
              {gapMax > gapMin ? (
                <>
                  Tiap kiriman memakai jeda acak antara {gapMin} dan {gapMax} menit, jadi jaraknya tidak selalu sama — pola yang presisi gampang dikenali
                  sebagai bot. Nomor yang mengatur sendiri di bawah memakai rentangnya masing-masing.
                </>
              ) : (
                <>Jeda maks sama dengan jeda min, jadi jaraknya selalu persis {gapMin} menit. Isi lebih besar supaya jaraknya beragam.</>
              )}
            </p>
            <div className="mt-3 flex items-center gap-2">
              {st.config.enabled ? (
                <>
                  <Button variant="primary" disabled={busy || !dirty} onClick={() => save(cfg)}>
                    Simpan pengaturan
                  </Button>
                  <Button variant="danger-outline" disabled={busy} onClick={() => save({ ...cfg, enabled: false })}>
                    Matikan auto kirim
                  </Button>
                </>
              ) : (
                <>
                  <Button disabled={busy || !dirty} onClick={() => save(cfg)}>
                    Simpan
                  </Button>
                  <Button variant="primary" disabled={busy || cfg.numbers.length === 0} onClick={() => setConfirmOn(true)}>
                    Nyalakan auto kirim
                  </Button>
                </>
              )}
            </div>
            {error && <p className="mt-2 text-sm text-danger">{error}</p>}
            {st.numbers.length > 0 && (
              <table className="mt-4 w-full text-sm">
                <thead className="text-left text-ink-3">
                  <tr>
                    <th className="py-1 pr-4 font-medium">Nomor</th>
                    <th className="py-1 pr-4 font-medium">Jeda &amp; jam</th>
                    <th className="py-1 pr-4 font-medium">Terakhir kirim</th>
                    <th className="py-1 font-medium">Boleh kirim lagi</th>
                  </tr>
                </thead>
                <tbody>
                  {st.numbers.map((n) => (
                    <tr key={key(n.server, n.session)} className="border-t border-line">
                      <td className="py-1 pr-4">{accountLabel(accounts, n.server, n.session)}</td>
                      <td className="py-1 pr-4 text-ink-2">
                        {n.plan.interval_minutes}
                        {n.plan.interval_max_minutes > n.plan.interval_minutes ? `-${n.plan.interval_max_minutes}` : ""} mnt · jam {n.plan.start_hour}-
                        {n.plan.end_hour}
                      </td>
                      <td className="py-1 pr-4">{time(n.last_sent)}</td>
                      <td className="py-1">
                        {/* Di luar jam aktifnya sendiri, nomor ini diam walau jedanya sudah lewat. */}
                        {!n.in_hours ? (
                          <span className="text-ink-3">di luar jam aktif</span>
                        ) : new Date(n.next_at) <= new Date(st.now) ? (
                          "sekarang"
                        ) : (
                          time(n.next_at)
                        )}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
          </Card>

          <div className="grid gap-4 lg:grid-cols-2">
            <DraftsCard onDone={load} />
            <CheckCard />
          </div>
        </div>

        <div className="max-w-[1100px]">
          <Card title="Log auto kirim" desc="30 kejadian terakhir sejak server terakhir dijalankan ulang.">
            {st.events.length === 0 ? (
              <p className="text-sm text-ink-3">Belum ada kiriman.</p>
            ) : (
              <ol className="space-y-1 text-sm">
                {st.events.map((e, i) => (
                  <li key={i} className="flex gap-2">
                    <span className="tabular w-28 shrink-0 text-ink-3">{time(e.at)}</span>
                    <span className="w-40 shrink-0 truncate">{accountLabel(accounts, e.server, e.session)}</span>
                    <span className="w-48 shrink-0 truncate">{e.name || (e.phone ? formatPhone(e.phone) : "")}</span>
                    <span className={e.ok ? "text-accent" : "text-warn"}>{e.message}</span>
                  </li>
                ))}
              </ol>
            )}
          </Card>
        </div>
      </div>

      <Dialog open={confirmOn} onOpenChange={setConfirmOn}>
        <DialogContent
          title="Nyalakan auto kirim?"
          description={`Sistem akan mengirim ${st.queued} pesan antrian secara otomatis, tanpa konfirmasi per pesan, bergiliran dari ${cfg.numbers.length} nomor, satu pesan per nomor tiap ${gapMax > gapMin ? `${gapMin}-${gapMax}` : gapMin} menit, jam aktif masing-masing (umum ${cfg.start_hour}:00–${cfg.end_hour}:00 WIB). Pastikan isi pesan di leads sudah benar.`}
        >
          <div className="mt-4 flex justify-end gap-2">
            <DialogClose asChild>
              <Button>Batal</Button>
            </DialogClose>
            <Button
              variant="primary"
              onClick={() => {
                setConfirmOn(false);
                save({ ...cfg, enabled: true });
              }}
            >
              Nyalakan
            </Button>
          </div>
        </DialogContent>
      </Dialog>
    </div>
  );
}

/** Isi pesan auto kirim ke banyak calon leads sekaligus dari template. */
function DraftsCard({ onDone }: { onDone: () => void }) {
  const guard = useGuard();
  const accounts = useAccounts();
  const [templates, setTemplates] = useState<Template[]>([]);
  const [tid, setTid] = useState(0);
  const [holder, setHolder] = useState("");
  const [onlyEmpty, setOnlyEmpty] = useState(true);
  const [label, setLabel] = useState("");
  const [waCheck, setWaCheck] = useState("");
  const { labels } = useLabels();
  const [result, setResult] = useState("");
  const [busy, setBusy] = useState(false);
  // Daftar calon leads yang cocok dengan filter, untuk ditinjau & dipilih.
  const [cands, setCands] = useState<Lead[] | null>(null);
  const [picking, setPicking] = useState(false);
  const [picked, setPicked] = useState<Set<number>>(new Set());

  useEffect(() => {
    guard(api.Templates())
      .then((l) => {
        setTemplates(l ?? []);
        if (l?.length) setTid(l[0].id);
      })
      .catch(() => {});
  }, [guard]);

  const i = holder.indexOf("/");
  const filter = {
    server: i > 0 ? holder.slice(0, i) : "",
    session: i > 0 ? holder.slice(i + 1) : holder,
    only_empty: onlyEmpty,
    label,
    wa_check: waCheck,
  };
  const fkey = JSON.stringify(filter);

  // Muat ulang tiap filter berubah, supaya jumlahnya selalu jujur.
  useEffect(() => {
    let batal = false;
    setCands(null);
    setPicked(new Set());
    guard(api.Candidates(JSON.parse(fkey)))
      .then((l) => !batal && setCands(l ?? []))
      .catch(() => !batal && setCands([]));
    return () => {
      batal = true;
    };
  }, [guard, fkey]);

  async function apply(ids?: number[]) {
    setBusy(true);
    setResult("");
    try {
      const r = await guard(api.ApplyDrafts({ ...JSON.parse(fkey), template_id: tid, lead_ids: ids }));
      setResult(`Pesan diisi ke ${r.updated} calon leads.`);
      setPicking(false);
      setPicked(new Set());
      setCands(null);
      guard(api.Candidates(JSON.parse(fkey)))
        .then((l) => setCands(l ?? []))
        .catch(() => setCands([]));
      onDone();
    } catch (e) {
      setResult(String(e));
    } finally {
      setBusy(false);
    }
  }

  const n = cands?.length ?? 0;
  const allPicked = n > 0 && picked.size === n;
  const toggle = (id: number) =>
    setPicked((p) => {
      const next = new Set(p);
      if (!next.delete(id)) next.add(id);
      return next;
    });

  return (
    <Card title="Isi pesan ke calon leads" desc="Mengisi pesan dari template ke leads berstatus Belum dichat yang belum pernah dikirimi. Bisa diubah per leads di panel leads.">
      {templates.length === 0 ? (
        <p className="text-sm text-ink-3">Buat template dulu di menu Template pesan.</p>
      ) : (
        <>
          <div className="grid grid-cols-2 gap-2">
            <div>
              <Label htmlFor="dr-tpl">Template</Label>
              <NativeSelect id="dr-tpl" value={tid} onChange={(e) => setTid(Number(e.target.value))}>
                {templates.map((t) => (
                  <option key={t.id} value={t.id}>
                    {t.name}
                  </option>
                ))}
              </NativeSelect>
            </div>
            <div>
              <Label htmlFor="dr-holder">Leads</Label>
              <NativeSelect id="dr-holder" value={holder} onChange={(e) => setHolder(e.target.value)}>
                <option value="">Semua calon leads</option>
                <option value="-">Belum dipegang nomor</option>
                {accounts.map((a) => (
                  <option key={key(a.server, a.session)} value={key(a.server, a.session)}>
                    Dipegang {accountLabel(accounts, a.server, a.session)}
                  </option>
                ))}
              </NativeSelect>
            </div>
            <div>
              <Label htmlFor="dr-label">Kategori (label)</Label>
              <LabelFilterSelect className="w-full" labels={labels} value={label} onChange={setLabel} allLabel="Semua kategori" />
            </div>
            <div>
              <Label htmlFor="dr-wa">Status nomor WA</Label>
              <NativeSelect id="dr-wa" value={waCheck} onChange={(e) => setWaCheck(e.target.value)}>
                {WA_CHECKS.map((c) => (
                  <option key={c.value} value={c.value}>
                    {c.label}
                  </option>
                ))}
              </NativeSelect>
            </div>
          </div>
          <label className="mt-2 flex items-center gap-2 text-sm">
            <input type="checkbox" checked={onlyEmpty} onChange={(e) => setOnlyEmpty(e.target.checked)} />
            Jangan timpa leads yang sudah punya pesan
          </label>

          <p className="mt-2 text-sm text-ink-2">
            {cands === null ? "Menghitung calon leads…" : <><span className="tabular font-medium text-ink">{n}</span> calon leads cocok dengan filter ini.</>}
          </p>

          <div className="mt-3 flex flex-wrap items-center gap-2">
            <Button variant="primary" disabled={busy || !tid || n === 0} onClick={() => apply()}>
              {busy ? "Mengisi…" : `Isi pesan ke semua (${n})`}
            </Button>
            <Button disabled={busy || !tid || n === 0} onClick={() => setPicking(true)}>
              Pilih sendiri…
            </Button>
            {result && <span className="text-sm text-ink-2">{result}</span>}
          </div>

          <Dialog open={picking} onOpenChange={setPicking}>
            <DialogContent title="Pilih calon leads" description="Hanya yang dicentang yang akan diisi pesan.">
              <div className="mt-3 flex items-center gap-3 border-b border-line pb-2">
                <label className="flex items-center gap-2 font-medium">
                  <input
                    type="checkbox"
                    checked={allPicked}
                    ref={(el) => {
                      if (el) el.indeterminate = picked.size > 0 && !allPicked;
                    }}
                    onChange={() => setPicked(allPicked ? new Set() : new Set((cands ?? []).map((l) => l.id)))}
                  />
                  Pilih semua
                </label>
                <span className="tabular ml-auto text-ink-3">
                  {picked.size} dari {n} dipilih
                </span>
              </div>
              <div className="max-h-[320px] overflow-auto">
                <table className="w-full text-left">
                  <tbody>
                    {(cands ?? []).map((l) => (
                      <tr key={l.id} className="border-b border-line last:border-b-0">
                        <td className="py-1 pr-2 align-top">
                          <input type="checkbox" checked={picked.has(l.id)} onChange={() => toggle(l.id)} />
                        </td>
                        <td className="w-full py-1">
                          <label className="flex cursor-pointer flex-wrap items-baseline gap-x-2">
                            <span className="font-medium">{l.name || formatPhone(l.phone)}</span>
                            {l.name && <span className="tabular text-ink-3">{formatPhone(l.phone)}</span>}
                            {l.category && <span className="text-ink-3">· {l.category}</span>}
                            {l.draft && <span className="text-ink-3">· sudah punya pesan</span>}
                          </label>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
              <div className="mt-4 flex justify-end gap-2">
                <DialogClose asChild>
                  <Button>Batal</Button>
                </DialogClose>
                <Button variant="primary" disabled={busy || picked.size === 0} onClick={() => apply([...picked])}>
                  {busy ? "Mengisi…" : `Isi pesan ke ${picked.size} terpilih`}
                </Button>
              </div>
            </DialogContent>
          </Dialog>
        </>
      )}
    </Card>
  );
}

/** Cek nomor leads terdaftar di WhatsApp, 30 per klik. */
function CheckCard() {
  const guard = useGuard();
  const [rep, setRep] = useState<CheckReport | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [onlyNew, setOnlyNew] = useState(true);

  async function run() {
    setBusy(true);
    setError("");
    try {
      setRep(await guard(api.CheckNumbers({ status: onlyNew ? "belum_dichat" : "", limit: 30 })));
    } catch (e) {
      setError(String(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Card
      title="Cek nomor WhatsApp"
      desc="Mengecek apakah nomor leads valid dan terdaftar di WhatsApp, 30 nomor per klik (dijeda supaya aman). Nomor tidak terdaftar ditandai dan dilewati auto kirim."
    >
      <label className="flex items-center gap-2 text-sm">
        <input type="checkbox" checked={onlyNew} onChange={(e) => setOnlyNew(e.target.checked)} />
        Hanya calon leads (Belum dichat)
      </label>
      <div className="mt-3 flex items-center gap-2">
        <Button variant="primary" disabled={busy} onClick={run}>
          {busy ? "Mengecek… (±25 detik)" : "Cek 30 nomor berikutnya"}
        </Button>
        {error && <span className="text-sm text-danger">{error}</span>}
      </div>
      {rep && (
        <div className="mt-3 text-sm">
          {rep.results.length === 0 ? (
            <p className="text-ink-3">Semua nomor sudah dicek.</p>
          ) : (
            <p>
              <span className="text-accent">{rep.ok} terdaftar</span> · <span className="text-danger">{rep.invalid} tidak terdaftar</span>
              {rep.failed > 0 && <span className="text-warn"> · {rep.failed} gagal dicek</span>} · dicek dari {rep.session}
            </p>
          )}
          <p className="text-ink-3">Sisa leads yang belum dicek: {rep.remaining_unchecked}</p>
          {rep.results.some((r) => r.status !== "ok") && (
            <ul className="mt-1 space-y-0.5">
              {rep.results
                .filter((r) => r.status !== "ok")
                .map((r) => (
                  <li key={r.input} className="text-danger">
                    {r.name || formatPhone(r.phone || r.input)}: {r.status === "invalid" ? "tidak terdaftar" : r.error || r.status}
                  </li>
                ))}
            </ul>
          )}
        </div>
      )}
    </Card>
  );
}
