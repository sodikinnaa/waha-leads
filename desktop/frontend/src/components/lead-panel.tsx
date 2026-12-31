import { HandlerSwitch } from "@/components/handler";
import { LeadForms } from "@/components/forms/lead-forms";
import { LeadInsightView } from "@/components/lead-insight";
import { Trash2, X } from "lucide-react";
import { useEffect, useState } from "react";
import { api, STATUSES, type Account, type Lead, type LeadDetail, type Status } from "@/lib/api";
import { accountLabel } from "@/lib/accounts";
import { useLabels } from "@/lib/labels";
import { useGuard } from "@/lib/session";
import { addDays, formatDateTime, formatPhone, todayWIB } from "@/lib/utils";
import { AttachmentView } from "./attachment";
import { DELETE_LEADS_INFO, DeleteDialog } from "./delete-dialog";
import { DraftBox } from "./draft-box";
import { OptOutActions } from "./optout-actions";
import { SendBox } from "./send-box";
import { Button } from "./ui/button";
import { Input, Label, NativeSelect, Textarea } from "./ui/input";

/** Panel kanan: detail satu leads, ubah status/jadwal, tambah catatan, riwayat chat. */
export function LeadPanel({
  id,
  accounts,
  onChanged,
  onClose,
  onDeleted,
  inChat = false,
}: {
  id: number;
  accounts: Account[];
  onChanged: (l: Lead) => void;
  onClose: () => void;
  onDeleted: (id: number) => void;
  /** Di halaman Chat: kirim pesan dan riwayat chat sudah ada di tengah. */
  inChat?: boolean;
}) {
  const guard = useGuard();
  const [detail, setDetail] = useState<LeadDetail | null>(null);
  const [error, setError] = useState("");
  const [note, setNote] = useState("");
  const [saving, setSaving] = useState(false);
  const [reload, setReload] = useState(0);
  const [checking, setChecking] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const { labels } = useLabels();
  const [label, setLabel] = useState("");

  // Pindah leads: kosongkan dulu. Muat ulang (setelah kirim pesan): tampilan lama tetap.
  useEffect(() => {
    setDetail(null);
    setError("");
    setNote("");
  }, [id]);
  useEffect(() => setLabel(detail?.lead.category ?? ""), [detail?.lead.category]);

  useEffect(() => {
    let alive = true;
    guard(api.Lead(id))
      .then((d) => alive && setDetail(d))
      .catch((e) => alive && setError(String(e)));
    return () => {
      alive = false;
    };
  }, [id, guard, reload]);

  async function save(patch: Parameters<typeof api.UpdateLead>[1]) {
    setSaving(true);
    setError("");
    try {
      const l = await guard(api.UpdateLead(id, patch));
      setDetail((d) => (d ? { ...d, lead: l } : d));
      onChanged(l);
      return true;
    } catch (e) {
      setError(String(e));
      return false;
    } finally {
      setSaving(false);
    }
  }

  const l = detail?.lead;
  const today = todayWIB();

  function applyLead(n: Lead) {
    setDetail((d) => (d ? { ...d, lead: n } : d));
    onChanged(n);
  }

  async function checkNumber() {
    if (!l) return;
    setChecking(true);
    setError("");
    try {
      const r = await guard(api.CheckNumbers({ lead_ids: [l.id] }));
      const res = r.results[0];
      if (res?.status === "error" || res?.status === "format") setError(res.error || "gagal mengecek nomor");
      else if (res) applyLead({ ...l, wa_check: res.status === "ok" ? "ok" : "invalid" });
    } catch (e) {
      setError(String(e));
    } finally {
      setChecking(false);
    }
  }

  return (
    <aside className="flex h-full w-[380px] shrink-0 flex-col border-l border-line bg-surface">
      <div className="flex items-start gap-2 border-b border-line px-4 py-3">
        <div className="min-w-0 flex-1">
          <div className="selectable truncate text-lg font-semibold">{l ? l.name || "Tanpa nama" : "…"}</div>
          {l && (
            <div className="selectable tabular mt-0.5 font-mono text-sm text-ink-2">
              {formatPhone(l.phone)}
              {l.category && <span className="ml-2 font-sans text-ink-3">{l.category}</span>}
            </div>
          )}
          {l && (
            <div className="mt-1 flex items-center gap-2 text-sm">
              {l.wa_check === "ok" && <span className="text-accent">✓ Terdaftar di WhatsApp</span>}
              {l.wa_check === "invalid" && <span className="text-danger">✕ Tidak terdaftar di WhatsApp</span>}
              {!l.wa_check && <span className="text-ink-3">Nomor belum dicek</span>}
              <button className="text-ink-2 underline decoration-line-strong underline-offset-2 hover:text-ink disabled:opacity-50" disabled={checking} onClick={checkNumber}>
                {checking ? "Mengecek…" : l.wa_check ? "Cek ulang" : "Cek nomor"}
              </button>
            </div>
          )}
        </div>
        {l && (
          <Button variant="ghost" size="icon" className="hover:text-danger" onClick={() => setDeleting(true)} aria-label="Hapus leads" title="Hapus leads">
            <Trash2 />
          </Button>
        )}
        <Button variant="ghost" size="icon" onClick={onClose} aria-label="Tutup">
          <X />
        </Button>
      </div>

      {error && <div className="border-b border-line bg-danger-soft px-4 py-2 text-danger">{error}</div>}

      {l && (
        <div className="flex-1 overflow-y-auto">
          {detail.opt_out && (
            <div className={"border-b border-line px-4 py-3 " + (detail.opt_out.review ? "bg-warn-soft" : "bg-danger-soft")}>
              <p className="mb-2">
                {detail.opt_out.review ? "Mungkin minta berhenti dihubungi. Kiriman otomatis ditahan." : "Minta berhenti (STOP). Tidak dikirimi pesan otomatis."}
                {detail.opt_out.body && <span className="selectable text-ink-2"> “{detail.opt_out.body}”</span>}
              </p>
              <OptOutActions entry={detail.opt_out} onDone={() => setReload((n) => n + 1)} />
            </div>
          )}
          <div className="grid grid-cols-2 gap-3 border-b border-line px-4 py-3">
            <div>
              <Label htmlFor="status">Status</Label>
              <NativeSelect
                id="status"
                value={l.status}
                disabled={saving}
                onChange={(e) => save({ status: e.target.value as Status })}
              >
                {STATUSES.map((s) => (
                  <option key={s.value} value={s.value}>
                    {s.label}
                  </option>
                ))}
              </NativeSelect>
            </div>
            <div>
              <Label htmlFor="fu">Follow up</Label>
              <Input
                id="fu"
                type="date"
                value={l.next_followup}
                disabled={saving}
                onChange={(e) => save({ next_followup: e.target.value })}
              />
            </div>
            <div className="col-span-2">
              <Label htmlFor="label">Label leads</Label>
              <form
                className="flex gap-1.5"
                onSubmit={(e) => {
                  e.preventDefault();
                  if (label.trim() !== l.category) save({ label: label.trim() });
                }}
              >
                <Input
                  id="label"
                  list="label-options"
                  placeholder="Contoh: Orang tua, Siswa"
                  value={label}
                  disabled={saving}
                  onChange={(e) => setLabel(e.target.value)}
                  onBlur={() => label.trim() !== l.category && save({ label: label.trim() })}
                />
                <datalist id="label-options">
                  {labels
                    .filter((x) => x.label)
                    .map((x) => (
                      <option key={x.label} value={x.label} />
                    ))}
                </datalist>
              </form>
            </div>
            {l.wa_session && !inChat && (
              <div className="col-span-2">
                <Label>Percakapan dipegang</Label>
                <HandlerSwitch key={`${l.wa_server}/${l.wa_session}/${l.id}`} info target={{ server: l.wa_server, session: l.wa_session, lead_id: l.id }} />
              </div>
            )}
            <div className="col-span-2">
              <Label htmlFor="wa">Dipegang nomor WA</Label>
              <NativeSelect
                id="wa"
                value={l.wa_session ? `${l.wa_server}/${l.wa_session}` : ""}
                disabled={saving}
                onChange={(e) => {
                  const v = e.target.value;
                  const i = v.indexOf("/");
                  save(v ? { wa_server: v.slice(0, i), wa_session: v.slice(i + 1) } : { wa_server: "", wa_session: "" });
                }}
              >
                <option value="">Belum dipegang nomor</option>
                {l.wa_session && !accounts.some((a) => a.server === l.wa_server && a.session === l.wa_session) && (
                  <option value={`${l.wa_server}/${l.wa_session}`}>{l.wa_session} (tidak aktif)</option>
                )}
                {accounts.map((a) => (
                  <option key={a.server + "/" + a.session} value={`${a.server}/${a.session}`}>
                    {accountLabel(accounts, a.server, a.session)}
                  </option>
                ))}
              </NativeSelect>
              <p className="mt-1 text-sm text-ink-3">Terisi otomatis dari nomor yang terakhir chat; ubah untuk membagi leads ke nomor lain.</p>
            </div>
            <div className="col-span-2 -mt-1 flex flex-wrap gap-1">
              {[
                ["Besok", addDays(today, 1)],
                ["3 hari", addDays(today, 3)],
                ["Minggu depan", addDays(today, 7)],
              ].map(([label, d]) => (
                <Button key={label} size="sm" variant="ghost" disabled={saving} onClick={() => save({ next_followup: d })}>
                  {label}
                </Button>
              ))}
              {l.next_followup && (
                <Button size="sm" variant="ghost" disabled={saving} onClick={() => save({ next_followup: "" })}>
                  Hapus jadwal
                </Button>
              )}
            </div>
          </div>

          <InsightSection key={l.id} id={l.id} />
          <FormsSection key={"f" + l.id} id={l.id} />

          <div className="border-b border-line px-4 py-3">
            <Label htmlFor="note">Catatan</Label>
            <form
              onSubmit={async (e) => {
                e.preventDefault();
                if (note.trim() && (await save({ note: note.trim() }))) setNote("");
              }}
            >
              <Textarea
                id="note"
                rows={2}
                placeholder="Contoh: minta demo hari Senin"
                value={note}
                onChange={(e) => setNote(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === "Enter" && (e.metaKey || e.ctrlKey)) e.currentTarget.form?.requestSubmit();
                }}
              />
              <div className="mt-1.5 flex justify-end">
                <Button size="sm" type="submit" disabled={saving || !note.trim()}>
                  Simpan catatan
                </Button>
              </div>
            </form>
            {l.notes && (
              <ul className="selectable mt-2 space-y-1 text-ink-2">
                {l.notes
                  .split("\n")
                  .reverse()
                  .map((line, i) => {
                    const [date, ...rest] = line.split(": ");
                    return rest.length ? (
                      <li key={i}>
                        <span className="tabular mr-1.5 font-mono text-sm text-ink-3">{date}</span>
                        {rest.join(": ")}
                      </li>
                    ) : (
                      <li key={i}>{line}</li>
                    );
                  })}
              </ul>
            )}
          </div>

          <DraftBox lead={l} onSaved={applyLead} />

          {!inChat && (
            <>
              <SendBox lead={l} accounts={accounts} onSent={() => setReload((n) => n + 1)} />

              <div className="px-4 py-3">
                <div className="mb-2 text-sm font-medium text-ink-2">Riwayat chat</div>
                {detail.sync_error && (
                  <p className="mb-2 rounded-md border border-line bg-paper px-2.5 py-1.5 text-xs text-ink-3">
                    Riwayat dari WhatsApp belum bisa ditarik: {detail.sync_error}
                  </p>
                )}
                {!detail.messages?.length ? (
                  <p className="text-ink-3">Belum ada chat yang tercatat untuk leads ini.</p>
                ) : (
                  <ol className="selectable space-y-2">
                    {detail.messages.map((m, i) => (
                      <li key={i} className={m.from_me ? "pl-8" : "pr-8"}>
                        <div
                          className={
                            m.from_me
                              ? "rounded-md bg-accent-soft px-2.5 py-1.5"
                              : "rounded-md border border-line bg-paper px-2.5 py-1.5"
                          }
                        >
                          {m.file && <AttachmentView file={m.file} />}
                          {(m.body || !m.file) && (
                            <p className="whitespace-pre-wrap">{m.body || <span className="text-ink-3">[media]</span>}</p>
                          )}
                        </div>
                        <div className={"mt-0.5 text-xs text-ink-3 " + (m.from_me ? "text-right" : "")}>
                          {m.from_me ? `Saya · ${m.session}` : "Kontak"} · {formatDateTime(m.ts)}
                        </div>
                      </li>
                    ))}
                  </ol>
                )}
              </div>
            </>
          )}
        </div>
      )}
      <DeleteDialog
        open={deleting}
        title={`Hapus leads ${l?.name || (l ? formatPhone(l.phone) : "")}?`}
        description={DELETE_LEADS_INFO}
        confirmLabel="Hapus leads"
        onClose={() => setDeleting(false)}
        onConfirm={async () => {
          await guard(api.DeleteLeads([id]));
          onDeleted(id);
        }}
      />
    </aside>
  );
}

/** Link personal dan jawaban formulir; dimuat saat dibuka. */
function FormsSection({ id }: { id: number }) {
  const [open, setOpen] = useState(false);
  return (
    <details className="border-b border-line px-4 py-3" onToggle={(e) => e.target === e.currentTarget && setOpen(e.currentTarget.open)}>
      <summary className="cursor-pointer font-medium">Formulir</summary>
      {open && (
        <div className="mt-3">
          <LeadForms id={id} />
        </div>
      )}
    </details>
  );
}

/** Skor dan analisis AI; dimuat saat dibuka. */
function InsightSection({ id }: { id: number }) {
  const [open, setOpen] = useState(false);
  return (
    <details className="border-b border-line px-4 py-3" onToggle={(e) => setOpen(e.currentTarget.open)}>
      <summary className="cursor-pointer font-medium">Skor dan analisis AI</summary>
      {open && (
        <div className="mt-3">
          <LeadInsightView id={id} />
        </div>
      )}
    </details>
  );
}
