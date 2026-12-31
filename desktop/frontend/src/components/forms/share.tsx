// Bagikan: link umum, link personal per leads, dan riwayat versi.
import { ExternalLink, RotateCcw } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { CopyButton, ExpirySelect, LinkRow } from "@/components/forms/links";
import { Failure } from "@/components/forms/parts";
import { api, errorText, type Lead } from "@/lib/api";
import { forms, type Form, type FormLink, type FormVersion } from "@/lib/forms";
import { useGuard } from "@/lib/session";
import { formatDateTime, formatPhone } from "@/lib/utils";

/** Cari satu leads; dipakai untuk link personal dan menghubungkan jawaban. */
export function LeadPicker({ onPick, label }: { onPick: (l: Lead) => void; label: string }) {
  const guard = useGuard();
  const [q, setQ] = useState("");
  const [found, setFound] = useState<Lead[]>([]);
  useEffect(() => {
    if (q.trim().length < 2) return setFound([]);
    const t = setTimeout(() => {
      guard(api.Leads("", q.trim(), "", "", "", "", ""))
        .then((l) => setFound((l ?? []).slice(0, 8)))
        .catch(() => setFound([]));
    }, 250);
    return () => clearTimeout(t);
  }, [q, guard]);
  return (
    <div className="relative">
      <Input aria-label={label} placeholder={label} value={q} onChange={(e) => setQ(e.target.value)} />
      {found.length > 0 && (
        <ul className="absolute z-10 mt-1 max-h-72 w-full overflow-y-auto rounded-md border border-line bg-surface py-1 shadow-[0_4px_16px_rgba(0,0,0,0.1)]">
          {found.map((l) => (
            <li key={l.id}>
              <button
                type="button"
                className="block w-full px-3 py-1.5 text-left hover:bg-paper"
                onClick={() => {
                  setQ("");
                  onPick(l);
                }}
              >
                {l.name || "Tanpa nama"} <span className="tabular text-sm text-ink-3">{formatPhone(l.phone)}</span>
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

export function ShareTab({ form, onRestored }: { form: Form; onRestored: (f: Form) => void }) {
  const guard = useGuard();
  const [links, setLinks] = useState<FormLink[] | null>(null);
  const [total, setTotal] = useState(0);
  const [versions, setVersions] = useState<FormVersion[]>([]);
  const [days, setDays] = useState(30);
  const [error, setError] = useState("");
  const load = useCallback(() => {
    guard(forms.links(form.id))
      .then((r) => {
        setLinks(r.links);
        setTotal(r.total);
      })
      .catch((e) => setError(errorText(e)));
    guard(forms.versions(form.id))
      .then((v) => setVersions(v ?? []))
      .catch(() => {});
  }, [guard, form.id]);
  useEffect(load, [load, form.version]);
  const open = form.status === "published";

  return (
    <div className="mx-auto max-w-[820px] space-y-10 pb-16">
      <section>
        <h2 className="font-medium">Link umum</h2>
        {!open && <p className="mt-1 text-warn">{form.status === "draft" ? "Formulir belum diterbitkan, jadi link ini belum bisa dibuka." : "Formulir sedang tidak menerima jawaban."}</p>}
        <div className="mt-2 flex flex-wrap items-center gap-2">
          <Input readOnly aria-label="Link umum" className="min-w-[220px] flex-1 font-mono" value={form.url} onFocus={(e) => e.target.select()} />
          <CopyButton text={form.url} />
          <Button size="sm" disabled={!open} onClick={() => api.Open(form.url)}>
            <ExternalLink />
            Buka
          </Button>
        </div>
      </section>
      <section>
        <h2 className="font-medium">Link personal</h2>
        <p className="mt-0.5 text-ink-2">Satu link untuk satu leads. Jawabannya langsung terhubung ke leads itu, dan isian yang sudah diketahui terisi sendiri.</p>
        {form.settings.contact === "anonymous" ? (
          <p className="mt-2 text-warn">Formulir anonim tidak bisa memakai link personal.</p>
        ) : !form.version ? (
          <p className="mt-2 text-ink-3">Terbitkan formulir dulu untuk membuat link personal.</p>
        ) : (
          <div className="mt-2 flex flex-wrap gap-2">
            <div className="min-w-[220px] flex-1">
              <LeadPicker label="Cari nama atau nomor leads" onPick={(l) => guard(forms.makeLink(form.id, l.id, days)).then(load).catch((e) => setError(errorText(e)))} />
            </div>
            <ExpirySelect value={days} onChange={setDays} />
          </div>
        )}
        <Failure>{error}</Failure>
        <ul className="mt-3 divide-y divide-line border-t border-line">
          {links?.map((l) => (
            <LinkRow key={l.id} link={l} title={l.lead_name || `Leads #${l.lead_id}`} onChanged={load} />
          ))}
        </ul>
        {links && total > links.length && (
          <Button size="sm" onClick={() => guard(forms.links(form.id, links.length)).then((r) => setLinks([...links, ...r.links])).catch((e) => setError(errorText(e)))}>
            Muat lebih banyak
          </Button>
        )}
      </section>
      <section>
        <h2 className="font-medium">Riwayat versi</h2>
        <p className="mt-0.5 text-ink-2">Mengembalikan versi lama mengisi draft; formulir yang tayang baru berubah setelah diterbitkan.</p>
        <ul className="mt-2 divide-y divide-line border-t border-line">
          {versions.map((v) => (
            <li key={v.version} className="flex flex-wrap items-center gap-2 py-2">
              <span className="font-medium">Versi {v.version}</span>
              {v.current && <span className="text-sm text-st-minat">sedang tayang</span>}
              <span className="text-sm text-ink-3">
                {formatDateTime(v.published_at)} · {v.definition.sections.reduce((n, s) => n + s.fields.length, 0)} isian · {v.responses} jawaban
              </span>
              <Button
                size="sm"
                className="ml-auto"
                onClick={() => confirm(`Ganti isi draft dengan versi ${v.version}? Perubahan draft yang belum diterbitkan akan hilang.`) && guard(forms.restore(form.id, v.version)).then(onRestored).catch((e) => setError(errorText(e)))}
              >
                <RotateCcw />
                Kembalikan
              </Button>
            </li>
          ))}
          {!versions.length && <li className="py-3 text-ink-3">Belum pernah diterbitkan.</li>}
        </ul>
      </section>
    </div>
  );
}
