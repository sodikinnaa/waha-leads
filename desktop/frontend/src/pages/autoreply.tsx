import { useCallback, useEffect, useState } from "react";
import { draftStatus, ReplyDraft } from "@/components/reply-draft";
import { Button } from "@/components/ui/button";
import { Dialog, DialogClose, DialogContent } from "@/components/ui/dialog";
import { Input, Label, NativeSelect, Textarea } from "@/components/ui/input";
import {
  api,
  CONFIRM_AUTO,
  errorText,
  type AIProvider,
  type AutoReply,
  type Persona,
  type ReplyAudience,
  type ReplyChange,
  type ReplyConfig,
  type ReplyNumber,
  type ReplyPause,
  type ReplyStatus,
  type ReplyTest,
  type RetryPreview,
} from "@/lib/api";
import { chatHash } from "@/lib/chatlink";
import { useGuard } from "@/lib/session";
import { cn, formatDateTime, formatPhone, relativeTime } from "@/lib/utils";

const RESULT: Record<string, [string, string]> = {
  sent: ["Terkirim", "text-accent"],
  handover: ["Ke CS", "text-warn"],
  discarded: ["Tidak dibalas", "text-ink-3"],
  uncertain: ["Tidak pasti", "text-warn"],
};
const PROGRESS: Record<string, string> = {
  waiting: "Menunggu pesan berikutnya…",
  writing: "AI sedang menulis…",
  ready: "Siap dikirim…",
  approved: "Disetujui, segera dikirim…",
  sending: "Sedang dikirim…",
};
const TEST_RESULT: Record<ReplyTest["result"], string> = {
  kirim: "Balasan ini langsung dikirim.",
  draft: "Balasan ini menjadi draft untuk ditinjau.",
  serahkan_ke_cs: "Tidak dikirim, diserahkan ke CS.",
  tidak_dibalas: "Tidak dibalas.",
};
const num = (n: number) => n.toLocaleString("id-ID");
const seconds = (ms: number) => (ms / 1000).toLocaleString("id-ID", { maximumFractionDigits: 1 }) + " dtk";
const cost = (v: number | null) => (v === null ? "" : "$" + v.toLocaleString("id-ID", { minimumFractionDigits: 4, maximumFractionDigits: 4 }));
const numberKey = (n: { server: string; session: string }) => `${n.server}/${n.session}`;
const numberName = (n: { phone?: string; session: string }) => (n.phone ? formatPhone(n.phone) : n.session);
const who = (r: { name?: string; phone: string }) => r.name || (r.phone.includes("@") ? "Nomor tersembunyi" : formatPhone(r.phone));

/** Auto balas: AI menjawab pesan yang baru masuk. */
export function AutoReplyPage({ onGo }: { onGo: (page: "ai" | "personas") => void }) {
  const guard = useGuard();
  const [st, setSt] = useState<ReplyStatus | null>(null);
  const [personas, setPersonas] = useState<Persona[] | null>(null);
  const [providers, setProviders] = useState<AIProvider[] | null>(null);
  const [history, setHistory] = useState<AutoReply[]>([]);
  const [more, setMore] = useState(false);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [number, setNumber] = useState<ReplyNumber | null>(null);
  const [editing, setEditing] = useState<{ reply: AutoReply; body: string } | null>(null);
  const [retry, setRetry] = useState<{ reply: AutoReply; preview: RetryPreview } | null>(null);
  const [confirm, setConfirm] = useState<{ change: ReplyChange; effects: string[] } | null>(null);

  const refresh = useCallback(async () => {
    const [s, h] = await Promise.all([guard(api.AutoReplyStatus()), guard(api.AutoReplyHistory(0))]);
    setSt(s);
    // Halaman lama yang sudah dimuat tetap tampil di bawah yang terbaru.
    setHistory((old) => [...h.entries, ...old.filter((o) => h.entries.length > 0 && o.id < h.entries[h.entries.length - 1].id)]);
    return h.entries.length;
  }, [guard]);

  useEffect(() => {
    const fail = (e: unknown) => setError(errorText(e));
    refresh()
      .then((n) => setMore(n >= 50))
      .catch(fail);
    guard(api.Personas()).then((p) => setPersonas(p ?? [])).catch(fail);
    guard(api.AIProviders()).then((r) => setProviders(r.providers ?? [])).catch(fail);
    const t = setInterval(() => {
      if (!document.hidden) refresh().catch(() => {});
    }, 10_000);
    return () => clearInterval(t);
  }, [guard, refresh]);

  async function run(action: () => Promise<unknown>) {
    setBusy(true);
    setError("");
    try {
      await action();
      return true;
    } catch (e) {
      setError(errorText(e));
      return false;
    } finally {
      setBusy(false);
    }
  }
  const apply = (change: ReplyChange, confirmed = false) =>
    run(async () => {
      try {
        setSt(await guard(api.SetAutoReply(change, confirmed)));
      } catch (e) {
        const msg = errorText(e);
        if (!msg.startsWith(CONFIRM_AUTO)) throw msg;
        setConfirm({ change, effects: msg.slice(CONFIRM_AUTO.length).split("\n") });
      }
    });
  const act = (action: () => Promise<void>) =>
    run(async () => {
      try {
        await guard(action());
      } finally {
        await refresh();
      }
    });

  if (!st || !personas || !providers) return <div className="p-4 text-ink-3">{error || "Memuat…"}</div>;
  const retryable = (r: AutoReply) => (r.status === "handover" || r.status === "discarded") && Date.now() / 1000 - r.last_ts < 12 * 3600;
  const tryAgain = (r: AutoReply) =>
    run(async () => {
      try {
        setRetry({ reply: r, preview: await guard(api.RetryAutoReply(r.id, "")) });
      } finally {
        await refresh();
      }
    });
  const missing = providers.length === 0 ? "ai" : personas.length === 0 ? "personas" : null;
  const on = st.config.enabled;
  const running = st.numbers.some((n) => n.active);
  const review = st.open.filter((r) => r.status === "review");
  const working = st.open.filter((r) => r.status !== "review");

  return (
    <div className="flex h-full min-w-0 flex-col">
      <header className="flex items-center gap-3 border-b border-line px-4 pt-4 pb-3">
        <h1 className="text-xl font-semibold">Auto balas</h1>
        <span className={running ? "font-medium text-accent" : "text-ink-3"}>{!on ? "Mati" : running ? "● Berjalan" : "Menyala, tapi belum ada nomor yang aktif"}</span>
        <span className="text-ink-3">
          · {num(st.ai_today)} dari {num(st.config.ai_per_day)} permintaan AI hari ini
        </span>
        <Button className="ml-auto" variant={on ? "danger-outline" : "primary"} disabled={busy || (!on && !!missing)} onClick={() => void apply({ enabled: !on })}>
          {on ? "Matikan semua" : "Nyalakan"}
        </Button>
      </header>
      {error && <div className="border-b border-line bg-danger-soft px-4 py-2 text-danger">{error}</div>}
      <div className="min-h-0 flex-1 overflow-y-auto p-4">
        <div className="max-w-[1100px] space-y-4">
          {missing && (
            <div className="flex items-center gap-3 rounded-[7px] border border-line bg-paper p-4">
              <p className="flex-1">{missing === "ai" ? "Tambahkan dulu penyedia AI yang akan menulis balasan." : "Buat dulu persona: cara AI berbicara ke pelanggan."}</p>
              <Button variant="primary" onClick={() => onGo(missing)}>
                {missing === "ai" ? "Buka Penyedia AI" : "Buka Persona"}
              </Button>
            </div>
          )}

          {st.needs_human.length > 0 && (
            <section className="rounded-[7px] border border-warn/40 bg-warn-soft/40 p-4">
              <h2 className="font-semibold text-warn">Perlu dijawab CS ({st.needs_human.length})</h2>
              <p className="text-sm text-ink-2">AI tidak membalas pesan ini. Hilang dari daftar setelah CS membalas di chatnya.</p>
              {st.needs_human.map((r) => (
                <ReplyRow key={r.id} r={r} warn>
                  {r.body && r.status === "handover" && (
                    <Button size="sm" disabled={busy} onClick={() => setEditing({ reply: r, body: r.body })}>
                      Pakai teks AI
                    </Button>
                  )}
                  {!r.body && retryable(r) && (
                    <Button size="sm" disabled={busy} onClick={() => void tryAgain(r)}>
                      Coba lagi
                    </Button>
                  )}
                  <Button size="sm" variant="ghost" disabled={busy} onClick={() => act(() => api.DiscardReply(r.id))}>
                    Tandai selesai
                  </Button>
                </ReplyRow>
              ))}
            </section>
          )}

          {review.length > 0 && (
            <section className="rounded-[7px] border border-line p-4">
              <h2 className="font-semibold">Draft menunggu ditinjau ({review.length})</h2>
              {review.map((r) => (
                <ReplyRow key={r.id} r={r}>
                  <Button size="sm" variant="primary" disabled={busy} onClick={() => act(() => api.ApproveReply(r.id, ""))}>
                    Kirim
                  </Button>
                  <Button size="sm" disabled={busy} onClick={() => setEditing({ reply: r, body: r.body })}>
                    Ubah
                  </Button>
                  <Button size="sm" variant="ghost" disabled={busy} onClick={() => act(() => api.DiscardReply(r.id))}>
                    Buang
                  </Button>
                </ReplyRow>
              ))}
            </section>
          )}

          {working.length > 0 && (
            <section className="rounded-[7px] border border-line p-4">
              <h2 className="font-semibold">Sedang diproses ({working.length})</h2>
              {working.map((r) => (
                <ReplyRow key={r.id} r={r}>
                  <span className="text-ink-3">{PROGRESS[r.status]}</span>
                </ReplyRow>
              ))}
            </section>
          )}

          <section className="rounded-[7px] border border-line p-4">
            <h2 className="font-semibold">Nomor WhatsApp</h2>
            <p className="max-w-[760px] text-sm text-ink-3">
              AI menjawab pesan yang baru masuk di nomor yang menyala. Isi chatnya dikirim ke penyedia AI utama. Grup, permintaan STOP, dan balasan otomatis bot lain dilewati.
            </p>
            {st.numbers.length === 0 && <p className="mt-2 text-ink-3">Belum ada nomor yang webhook-nya terpasang. Pasang dulu di halaman Nomor WhatsApp.</p>}
            {st.numbers.length > 0 && (
              <table className="mt-2 w-full border-collapse text-left">
                <thead className="text-sm text-ink-3">
                  <tr className="border-b border-line">
                    <th className="py-1.5 pr-2 font-medium">Nomor</th>
                    <th className="px-2 py-1.5 font-medium">Persona</th>
                    <th className="px-2 py-1.5 font-medium">Mode</th>
                    <th className="px-2 py-1.5 font-medium">Yang dibalas</th>
                    <th className="px-2 py-1.5 font-medium">Jeda</th>
                    <th className="px-2 py-1.5 font-medium">Jam aktif</th>
                    <th className="py-1.5 pl-2" />
                  </tr>
                </thead>
                <tbody>
                  {st.numbers.map((n) => (
                    <tr key={numberKey(n)} className="border-b border-line/70 align-top" data-number={n.session}>
                      <td className="py-2 pr-2">
                        <div className="font-medium whitespace-nowrap">{numberName(n)}</div>
                        <div className={cn("text-sm", n.active ? "text-accent" : n.problem ? "text-warn" : "text-ink-3")}>
                          {n.active ? `● Aktif · ${n.sent_today} terkirim hari ini` : n.problem || "Mati"}
                        </div>
                      </td>
                      <td className="px-2 py-2">{n.persona || <span className="text-ink-3">Belum dipilih</span>}</td>
                      <td className="px-2 py-2">{n.auto ? "Kirim otomatis" : "Tinjau dulu"}</td>
                      <td className={cn("px-2 py-2", n.audience === "semua" && "text-warn")}>{n.audience === "semua" ? "Semua orang" : "Leads saja"}</td>
                      <td className="px-2 py-2 whitespace-nowrap">
                        {n.delay_seconds} dtk
                        <div className="text-sm text-ink-3">maks {n.max_wait_seconds} dtk</div>
                      </td>
                      <td className="px-2 py-2 whitespace-nowrap">{n.start_hour === 0 && n.end_hour === 24 ? "Sepanjang hari" : `${n.start_hour}.00–${n.end_hour}.00`}</td>
                      <td className="py-1.5 pl-2">
                        <div className="flex justify-end gap-1">
                          <Button size="sm" disabled={busy} onClick={() => setNumber(n)}>
                            Atur
                          </Button>
                          <Button
                            size="sm"
                            variant={n.enabled ? "danger-outline" : "primary"}
                            disabled={busy || (!n.enabled && !!missing)}
                            onClick={() => (n.enabled || n.persona_id ? void apply({ number: { server: n.server, session: n.session, enabled: !n.enabled } }) : setNumber(n))}
                          >
                            {n.enabled ? "Matikan" : "Nyalakan"}
                          </Button>
                        </div>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
          </section>

          <TestMode key={`tes/${st.config.test_mode}/${st.config.test_phones.join()}`} config={st.config} busy={busy} onSave={(c) => void apply(c)} />
          <Limits key={JSON.stringify(st.config)} config={st.config} busy={busy} onSave={(c) => void apply(c)} />
          <Paused list={st.paused} numbers={st.numbers} busy={busy} onResume={(p) => act(() => api.PauseAutoReply({ server: p.server, session: p.session, phone: p.contact || undefined, resume: true }))} />
          <TryBox numbers={st.numbers} personas={personas} />

          {history.length > 0 && (
            <section className="rounded-[7px] border border-line p-4">
              <h2 className="font-semibold">Riwayat</h2>
              <table className="mt-2 w-full table-fixed border-collapse text-left">
                <thead className="text-sm text-ink-3">
                  <tr className="border-b border-line">
                    <th className="w-[150px] py-1.5 pr-2 font-medium">Kontak</th>
                    <th className="px-2 py-1.5 font-medium">Pesan dan balasan</th>
                    <th className="w-[190px] px-2 py-1.5 font-medium">Hasil</th>
                    <th className="w-[150px] py-1.5 pl-2 text-right font-medium">AI</th>
                  </tr>
                </thead>
                <tbody>
                  {history.map((r) => (
                    <tr key={r.id} className="border-b border-line/70 align-top">
                      <td className="py-2 pr-2">
                        <Contact r={r} />
                        <div className="text-sm text-ink-3">{formatDateTime(r.last_ts)}</div>
                      </td>
                      <td className="px-2 py-2">
                        <Exchange r={r} />
                      </td>
                      <td className="px-2 py-2">
                        <div className={cn("font-medium", RESULT[r.status]?.[1])}>
                          {RESULT[r.status]?.[0]}
                          {r.manual && r.status === "sent" && <span className="font-normal text-ink-3"> · disetujui</span>}
                        </div>
                        {r.status === "sent" && r.sent_at ? <div className="text-sm text-ink-3">dalam {num(Math.max(0, r.sent_at - r.last_ts))} dtk</div> : null}
                        {r.reason && <div className="text-sm break-words text-ink-3">{r.reason}</div>}
                        {r.error && <div className="text-sm break-words text-danger">{r.error}</div>}
                        {retryable(r) && (
                          <Button size="sm" className="mt-1" disabled={busy} onClick={() => void tryAgain(r)}>
                            Coba lagi
                          </Button>
                        )}
                      </td>
                      <td className="tabular py-2 pl-2 text-right text-sm text-ink-3">
                        {r.latency_ms > 0 || r.tokens_in > 0 ? (
                          <>
                            <div className="text-ink-2">{seconds(r.latency_ms)}</div>
                            <div>
                              {num(r.tokens_in)} / {num(r.tokens_out)} token
                            </div>
                            <div>{r.tokens_in > 0 && r.cost_usd === null ? "Harga belum diisi" : cost(r.cost_usd)}</div>
                          </>
                        ) : (
                          "Tidak dipakai"
                        )}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
              {more && (
                <Button
                  className="mt-3"
                  disabled={busy}
                  onClick={() =>
                    void run(async () => {
                      const r = await guard(api.AutoReplyHistory(history[history.length - 1].id));
                      setHistory((h) => [...h, ...r.entries]);
                      setMore(r.entries.length >= 50);
                    })
                  }
                >
                  Muat yang lebih lama
                </Button>
              )}
            </section>
          )}
        </div>
      </div>

      <Dialog open={!!number} onOpenChange={(o) => !o && setNumber(null)}>
        {number && (
          <NumberDialog
            n={number}
            personas={personas}
            onSave={(change) => {
              setNumber(null);
              void apply({ number: { server: number.server, session: number.session, ...change } });
            }}
          />
        )}
      </Dialog>
      <Dialog open={!!editing} onOpenChange={(o) => !o && setEditing(null)}>
        {editing && (
          <DialogContent className="w-[520px]" title={`Balas ${who(editing.reply)}`} description={editing.reply.reason}>
            <p className="mb-2 max-h-32 overflow-y-auto border-l-2 border-line-strong pl-2 break-words whitespace-pre-wrap text-ink-2">{editing.reply.incoming}</p>
            <Textarea aria-label="Isi balasan" autoFocus rows={6} maxLength={4000} value={editing.body} onChange={(e) => setEditing({ ...editing, body: e.target.value })} />
            <div className="mt-3 flex justify-end gap-2">
              <DialogClose asChild>
                <Button>Batal</Button>
              </DialogClose>
              <Button
                variant="primary"
                disabled={!editing.body.trim()}
                onClick={() => {
                  const { reply, body } = editing;
                  setEditing(null);
                  void act(() => api.ApproveReply(reply.id, body.trim()));
                }}
              >
                Kirim
              </Button>
            </div>
          </DialogContent>
        )}
      </Dialog>
      <Dialog open={!!retry} onOpenChange={(o) => !o && setRetry(null)}>
        {retry && (
          <DialogContent className="w-[660px]" title={`Coba lagi untuk ${who(retry.reply)}`} description={draftStatus(retry.preview)}>
            <ReplyDraft
              incoming={retry.reply.incoming}
              preview={retry.preview}
              busy={busy}
              onRegenerate={() => void tryAgain(retry.reply)}
              onSend={(text) => {
                const { reply, preview } = retry;
                setRetry(null);
                void act(() => api.RetryAutoReply(reply.id, preview.confirm_code!, text).then(() => undefined));
              }}
            />
          </DialogContent>
        )}
      </Dialog>
      <Dialog open={!!confirm} onOpenChange={(o) => !o && setConfirm(null)}>
        {confirm && (
          <DialogContent className="w-[480px]" title="Aktifkan pengiriman otomatis?" description="Pesan akan terkirim ke pelanggan tanpa ditinjau orang.">
            <ul className="mb-4 list-disc space-y-1 pl-4">
              {confirm.effects.map((e) => (
                <li key={e}>{e}</li>
              ))}
            </ul>
            <div className="flex justify-end gap-2">
              <DialogClose asChild>
                <Button>Batal</Button>
              </DialogClose>
              <Button
                variant="primary"
                onClick={() => {
                  setConfirm(null);
                  void apply(confirm.change, true);
                }}
              >
                Aktifkan
              </Button>
            </div>
          </DialogContent>
        )}
      </Dialog>
    </div>
  );
}

function Contact({ r }: { r: AutoReply }) {
  return r.lead_id ? (
    <a className="font-medium break-words hover:underline" href={chatHash(r.lead_id)}>
      {who(r)}
    </a>
  ) : (
    <span className="font-medium">{who(r)}</span>
  );
}

function Exchange({ r }: { r: AutoReply }) {
  return (
    <div className="selectable space-y-1">
      <p className="border-l-2 border-line-strong pl-2 break-words whitespace-pre-wrap text-ink-2">{r.incoming}</p>
      {r.body && <p className="break-words whitespace-pre-wrap">{r.body}</p>}
    </div>
  );
}

function ReplyRow({ r, warn, children }: { r: AutoReply; warn?: boolean; children: React.ReactNode }) {
  return (
    <div className="flex items-start gap-4 border-t border-line/70 py-2.5 first-of-type:mt-2">
      <div className="w-[190px] shrink-0">
        <Contact r={r} />
        <div className="text-sm text-ink-3">
          {relativeTime(r.last_ts)} · {r.session}
        </div>
      </div>
      <div className="min-w-0 flex-1">
        <Exchange r={r} />
        {(r.reason || r.error) && <p className={cn("mt-1 text-sm break-words", warn ? "font-medium text-warn" : "text-ink-3")}>{[r.reason, r.error].filter(Boolean).join(" ")}</p>}
      </div>
      <div className="flex shrink-0 items-center gap-1">
        {warn && r.lead_id && (
          <a className="inline-flex h-7 items-center rounded-[5px] bg-accent px-2.5 text-sm font-medium text-white hover:bg-accent-hover" href={chatHash(r.lead_id)}>
            Buka chat
          </a>
        )}
        {children}
      </div>
    </div>
  );
}

function NumberDialog({ n, personas, onSave }: { n: ReplyNumber; personas: Persona[]; onSave: (change: Partial<ReplyNumber>) => void }) {
  const [v, setV] = useState({
    persona_id: n.persona_id,
    auto: n.auto,
    audience: n.audience,
    delay_seconds: n.delay_seconds,
    max_wait_seconds: n.max_wait_seconds,
    start_hour: n.start_hour,
    end_hour: n.end_hour,
  });
  const set = (patch: Partial<typeof v>) => setV({ ...v, ...patch });
  const field = (id: string, label: string, key: "delay_seconds" | "max_wait_seconds" | "start_hour" | "end_hour", min: number, max: number) => (
    <div>
      <Label htmlFor={id}>{label}</Label>
      <Input id={id} type="number" min={min} max={max} value={v[key]} onChange={(e) => set({ [key]: Number(e.target.value) })} />
    </div>
  );
  return (
    <DialogContent className="max-h-[90vh] w-[520px] overflow-y-auto" title={`Auto balas ${numberName(n)}`}>
      <div className="space-y-3">
        <div className="grid grid-cols-2 gap-3">
          <div>
            <Label htmlFor="ar-persona">Persona</Label>
            <NativeSelect id="ar-persona" value={v.persona_id} onChange={(e) => set({ persona_id: Number(e.target.value) })}>
              <option value={0}>Pilih persona…</option>
              {personas.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.name}
                </option>
              ))}
            </NativeSelect>
          </div>
          <div>
            <Label htmlFor="ar-mode">Mode</Label>
            <NativeSelect id="ar-mode" value={v.auto ? "auto" : "review"} onChange={(e) => set({ auto: e.target.value === "auto" })}>
              <option value="review">Tinjau dulu</option>
              <option value="auto">Kirim otomatis</option>
            </NativeSelect>
          </div>
        </div>
        {v.auto && <p className="text-sm text-warn">AI langsung mengirim balasannya. Yang tidak diketahui jawabannya, atau berisi angka dan link di luar daftar fakta, diserahkan ke CS.</p>}
        <div>
          <Label htmlFor="ar-audience">Yang dibalas</Label>
          <NativeSelect id="ar-audience" value={v.audience} onChange={(e) => set({ audience: e.target.value as ReplyAudience })}>
            <option value="leads">Hanya leads (hasil impor, atau berstatus Minat / Closing)</option>
            <option value="semua">Semua orang yang chat</option>
          </NativeSelect>
          {v.audience === "semua" && (
            <p className="mt-1 rounded-[5px] bg-warn-soft px-2.5 py-1.5 text-sm text-warn">
              Chat pribadi keluarga dan teman di nomor ini ikut dikirim ke penyedia AI dan bisa dibalas AI. Pilih ini hanya kalau nomornya khusus untuk usaha.
            </p>
          )}
        </div>
        <div className="grid grid-cols-2 gap-3">
          {field("ar-delay", "Jeda setelah pesan terakhir (dtk)", "delay_seconds", 5, 600)}
          {field("ar-max", "Paling lama menunggu (dtk)", "max_wait_seconds", 5, 1800)}
          {field("ar-start", "Mulai (jam WIB)", "start_hour", 0, 23)}
          {field("ar-end", "Selesai (jam WIB)", "end_hour", 1, 24)}
        </div>
        <p className="text-sm text-ink-3">Pesan beruntun dijawab sekali. Di luar jam aktif, pesannya masuk daftar Perlu dijawab CS.</p>
      </div>
      <div className="mt-4 flex justify-end gap-2">
        <DialogClose asChild>
          <Button>Batal</Button>
        </DialogClose>
        <Button variant="primary" onClick={() => onSave(v)}>
          Simpan
        </Button>
      </div>
    </DialogContent>
  );
}

function TestMode({ config, busy, onSave }: { config: ReplyConfig; busy: boolean; onSave: (c: Partial<ReplyConfig>) => void }) {
  const [text, setText] = useState(config.test_phones.join("\n"));
  const phones = text.split(/[\n,;]+/).map((s) => s.trim()).filter(Boolean);
  const dirty = phones.join() !== config.test_phones.join();
  return (
    <section className={cn("rounded-[7px] border p-4", config.test_mode ? "border-warn/40 bg-warn-soft/40" : "border-line")}>
      <div className="flex items-start gap-4">
        <div className="flex-1">
          <h2 className="font-semibold">
            Mode testing {config.test_mode && <span className="font-medium text-warn">· Menyala, pelanggan lain tidak dibalas</span>}
          </h2>
          <p className="max-w-[760px] text-sm text-ink-3">Hanya nomor di bawah yang dibalas, juga kalau bukan leads. STOP, jeda, dan batas balasan tetap berlaku.</p>
        </div>
        <Button variant={config.test_mode ? "danger-outline" : "secondary"} disabled={busy || (!config.test_mode && phones.length === 0)} onClick={() => onSave({ test_mode: !config.test_mode, test_phones: phones })}>
          {config.test_mode ? "Matikan mode testing" : "Nyalakan mode testing"}
        </Button>
      </div>
      <div className="mt-3 max-w-[360px]">
        <Label htmlFor="ar-test">Nomor testing, satu per baris</Label>
        <Textarea id="ar-test" rows={3} placeholder="0812xxxxxxxx" value={text} onChange={(e) => setText(e.target.value)} />
      </div>
      {dirty && (
        <Button className="mt-2" variant="primary" disabled={busy} onClick={() => onSave({ test_phones: phones })}>
          Simpan nomor testing
        </Button>
      )}
    </section>
  );
}

function Limits({ config, busy, onSave }: { config: ReplyConfig; busy: boolean; onSave: (c: Partial<ReplyConfig>) => void }) {
  const [c, setC] = useState(config);
  const dirty = JSON.stringify(c) !== JSON.stringify(config);
  return (
    <section className="rounded-[7px] border border-line p-4">
      <h2 className="mb-3 font-semibold">Pengaman</h2>
      <div className="grid grid-cols-[repeat(auto-fit,minmax(200px,1fr))] items-start gap-3">
        <div>
          <Label htmlFor="ar-pause">Diam setelah CS membalas (jam)</Label>
          <Input id="ar-pause" type="number" min={0.5} max={720} step={0.5} value={c.human_pause_minutes / 60} onChange={(e) => setC({ ...c, human_pause_minutes: Math.round(Number(e.target.value) * 60) })} />
          <p className="mt-1 text-sm text-ink-3">Berlaku per kontak, dihitung dari pesan CS terakhir. Template, Auto kirim, dan Auto follow up tidak dihitung.</p>
        </div>
        <div>
          <Label htmlFor="ar-hour">Maks balasan per kontak per jam</Label>
          <Input id="ar-hour" type="number" min={1} max={60} value={c.max_per_hour} onChange={(e) => setC({ ...c, max_per_hour: Number(e.target.value) })} />
          <p className="mt-1 text-sm text-ink-3">Lewat dari ini dianggap bot: dijeda dan diserahkan ke CS.</p>
        </div>
        <div>
          <Label htmlFor="ar-day">Maks balasan per kontak per hari</Label>
          <Input id="ar-day" type="number" min={1} max={300} value={c.max_per_day} onChange={(e) => setC({ ...c, max_per_day: Number(e.target.value) })} />
        </div>
        <div>
          <Label htmlFor="ar-ai">Maks permintaan AI per hari</Label>
          <Input id="ar-ai" type="number" min={1} max={5000} value={c.ai_per_day} onChange={(e) => setC({ ...c, ai_per_day: Number(e.target.value) })} />
        </div>
      </div>
      {dirty && (
        <div className="mt-3 flex gap-2">
          <Button
            variant="primary"
            disabled={busy}
            onClick={() => onSave({ human_pause_minutes: c.human_pause_minutes, max_per_hour: c.max_per_hour, max_per_day: c.max_per_day, ai_per_day: c.ai_per_day })}
          >
            Simpan pengaman
          </Button>
          <Button disabled={busy} onClick={() => setC(config)}>
            Batal
          </Button>
        </div>
      )}
    </section>
  );
}

function Paused({ list, numbers, busy, onResume }: { list: ReplyPause[]; numbers: ReplyNumber[]; busy: boolean; onResume: (p: ReplyPause) => void }) {
  if (list.length === 0) return null;
  const label = (p: ReplyPause) => numberName(numbers.find((n) => numberKey(n) === numberKey(p)) ?? p);
  return (
    <section className="rounded-[7px] border border-line p-4">
      <h2 className="font-semibold">Dijeda ({list.length})</h2>
      {list.map((p) => (
        <div key={`${numberKey(p)}/${p.contact}`} className="flex items-center gap-4 border-t border-line/70 py-2 first-of-type:mt-2">
          <div className="w-[220px] shrink-0 font-medium">{p.contact ? who({ name: p.name, phone: p.contact }) : "Seluruh nomor"}</div>
          <div className="min-w-0 flex-1 text-ink-2">
            {p.reason} {p.until === -1 ? "Sampai dilanjutkan." : `Sampai ${formatDateTime(p.until)}.`}
            <span className="text-ink-3"> · {label(p)}</span>
          </div>
          <Button size="sm" disabled={busy} onClick={() => onResume(p)}>
            Lanjutkan
          </Button>
        </div>
      ))}
    </section>
  );
}

function TryBox({ numbers, personas }: { numbers: ReplyNumber[]; personas: Persona[] }) {
  const guard = useGuard();
  const [message, setMessage] = useState("");
  const [persona, setPersona] = useState(0);
  const [key, setKey] = useState("");
  const [out, setOut] = useState<ReplyTest | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const n = numbers.find((x) => numberKey(x) === key) ?? numbers.find((x) => x.persona_id > 0) ?? numbers[0];
  const id = persona || n?.persona_id || 0;

  async function run() {
    setBusy(true);
    setError("");
    setOut(null);
    try {
      setOut(await guard(api.TestAutoReply({ message, server: n?.server ?? "", session: n?.session ?? "", persona_id: id })));
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  }
  if (personas.length === 0) return null;
  return (
    <section className="rounded-[7px] border border-line p-4">
      <h2 className="font-semibold">Coba</h2>
      <p className="mb-3 text-sm text-ink-3">Tulis seolah-olah kamu pelanggan baru. Tidak ada pesan yang terkirim atau tersimpan.</p>
      <div className="grid grid-cols-[1fr_200px_200px_auto] items-end gap-3">
        <div>
          <Label htmlFor="ar-try">Pesan pelanggan</Label>
          <Input id="ar-try" value={message} maxLength={1000} placeholder="Misalnya: biayanya berapa kak?" onChange={(e) => setMessage(e.target.value)} onKeyDown={(e) => e.key === "Enter" && message.trim() && id && !busy && void run()} />
        </div>
        <div>
          <Label htmlFor="ar-try-number">Nomor</Label>
          <NativeSelect id="ar-try-number" value={n ? numberKey(n) : ""} onChange={(e) => setKey(e.target.value)}>
            {numbers.map((x) => (
              <option key={numberKey(x)} value={numberKey(x)}>
                {numberName(x)}
              </option>
            ))}
          </NativeSelect>
        </div>
        <div>
          <Label htmlFor="ar-try-persona">Persona</Label>
          <NativeSelect id="ar-try-persona" value={id} onChange={(e) => setPersona(Number(e.target.value))}>
            {id === 0 && <option value={0}>Pilih persona…</option>}
            {personas.map((p) => (
              <option key={p.id} value={p.id}>
                {p.name}
              </option>
            ))}
          </NativeSelect>
        </div>
        <Button variant="primary" disabled={busy || !message.trim() || !id} onClick={() => void run()}>
          {busy ? "Menulis…" : "Coba"}
        </Button>
      </div>
      {error && <p className="mt-3 text-danger">{error}</p>}
      {out && (
        <div className="mt-3 rounded-[5px] bg-paper p-3" data-try-result>
          {out.reply && <p className="selectable mb-1.5 break-words whitespace-pre-wrap">{out.reply}</p>}
          <p className={cn("text-sm font-medium", out.result === "kirim" || out.result === "draft" ? "text-accent" : "text-warn")}>
            {TEST_RESULT[out.result]} {out.reason}
          </p>
          {out.error && <p className="text-sm text-danger">{out.error}</p>}
          {out.blockers.length > 0 && <p className="text-sm text-ink-2">Saat ini belum jalan: {out.blockers.join(" ")}</p>}
          {out.tokens_in > 0 && (
            <p className="mt-1 text-sm text-ink-3">
              {seconds(out.latency_ms)} · {num(out.tokens_in)} / {num(out.tokens_out)} token
            </p>
          )}
        </div>
      )}
    </section>
  );
}
