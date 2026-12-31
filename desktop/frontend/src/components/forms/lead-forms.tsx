// Formulir di panel leads: link personal, jawaban, dan data tambahannya.
import { useCallback, useEffect, useState } from "react";
import { NativeSelect } from "@/components/ui/input";
import { ExpirySelect, LinkRow } from "@/components/forms/links";
import { Failure } from "@/components/forms/parts";
import { Activity, AnswerList } from "@/components/forms/responses";
import { errorText } from "@/lib/api";
import { attrLabel, forms, REVIEW, type FormSummary, type LeadFormsData } from "@/lib/forms";
import { useGuard } from "@/lib/session";
import { formatDateTime } from "@/lib/utils";

const EXTRA: Record<string, string> = { phone_other: "Nomor lain" };

export function LeadForms({ id }: { id: number }) {
  const guard = useGuard();
  const [d, setD] = useState<LeadFormsData | null>(null);
  const [list, setList] = useState<FormSummary[]>([]);
  const [days, setDays] = useState(30);
  const [error, setError] = useState("");
  const load = useCallback(() => {
    guard(forms.lead(id))
      .then(setD)
      .catch((e) => setError(errorText(e)));
  }, [guard, id]);
  useEffect(() => {
    load();
    guard(forms.list({ status: "published", limit: 100 }))
      .then((r) => setList(r.forms.filter((f) => f.contact !== "anonymous")))
      .catch(() => {});
  }, [load, guard]);
  if (!d) return error ? <Failure>{error}</Failure> : <p className="text-ink-3">Memuat…</p>;
  const extra = Object.entries(d.extra?.fields ?? {});
  return (
    <div className="space-y-4">
      <div className="flex gap-2">
        <NativeSelect
          aria-label="Buat link formulir"
          className="min-w-0 flex-1"
          value=""
          disabled={!list.length}
          onChange={(e) => e.target.value && guard(forms.makeLink(Number(e.target.value), id, days)).then(load).catch((x) => setError(errorText(x)))}
        >
          <option value="">{list.length ? "Buat link personal untuk…" : "Belum ada formulir yang terbit"}</option>
          {list.map((f) => (
            <option key={f.id} value={f.id}>
              {f.title}
            </option>
          ))}
        </NativeSelect>
        <ExpirySelect value={days} onChange={setDays} />
      </div>
      <Failure>{error}</Failure>
      {!!d.links?.length && (
        <ul className="divide-y divide-line border-y border-line">
          {d.links.map((l) => (
            <LinkRow key={l.id} link={l} title={l.form_title} onChanged={load} />
          ))}
        </ul>
      )}
      {d.responses?.map((r) => (
        <details key={r.id}>
          <summary className="cursor-pointer">
            <span className="font-medium">{r.form_title}</span>{" "}
            <span className="text-sm text-ink-3">
              {formatDateTime(r.submitted_at)} · {REVIEW[r.review_status]}
            </span>
          </summary>
          <div className="mt-2 space-y-3 border-l-2 border-line pl-3">
            <AnswerList response={r.id} answers={r.answers ?? []} />
            {r.ai_analysis?.result?.summary && (
              <p>
                <span className="block text-sm text-ink-3">Analisis AI</span>
                {r.ai_analysis.result.summary}
              </p>
            )}
            {r.note && (
              <p>
                <span className="block text-sm text-ink-3">Catatan internal</span>
                {r.note}
              </p>
            )}
          </div>
        </details>
      ))}
      {!d.links?.length && !d.responses?.length && <p className="text-ink-3">Belum ada formulir untuk leads ini.</p>}
      {(extra.length > 0 || !!d.extra?.tags?.length) && (
        <dl className="space-y-1">
          {!!d.extra.tags?.length && (
            <div className="flex gap-3">
              <dt className="w-24 shrink-0 text-ink-3">Tag</dt>
              <dd>{d.extra.tags.join(", ")}</dd>
            </div>
          )}
          {extra.map(([k, v]) => (
            <div key={k} className="flex gap-3">
              <dt className="w-24 shrink-0 text-ink-3">{EXTRA[k] ?? attrLabel(k)}</dt>
              <dd className="selectable min-w-0 break-words">{v}</dd>
            </div>
          ))}
        </dl>
      )}
      {!!d.activity?.length && (
        <details>
          <summary className="cursor-pointer text-sm text-ink-2">Riwayat formulir</summary>
          <div className="mt-2">
            <Activity list={d.activity} />
          </div>
        </details>
      )}
    </div>
  );
}
