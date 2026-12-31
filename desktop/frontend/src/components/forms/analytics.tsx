// Grafik dan angka formulir. Setiap grafik juga punya angkanya dalam teks.
import { useEffect, useState } from "react";
import { NativeSelect } from "@/components/ui/input";
import { Failure } from "@/components/forms/parts";
import { errorText } from "@/lib/api";
import { forms, percent, type Analytics, type FieldStats, type NameCount } from "@/lib/forms";
import { useGuard } from "@/lib/session";
import { cn, formatDate } from "@/lib/utils";

const num = (n: number) => n.toLocaleString("id-ID", { maximumFractionDigits: 2 });
// Urutan tetap, lolos pemeriksaan buta warna untuk potongan yang bersebelahan.
const SLICES = ["#1f8a5b", "#3f6fb0", "#c9871f", "#7d55b8", "#c8527a"];

export function Bars({ rows, total }: { rows: NameCount[]; total?: number }) {
  const max = Math.max(1, ...rows.map((r) => r.count));
  const sum = total ?? rows.reduce((n, r) => n + r.count, 0);
  return (
    <ul className="space-y-1.5">
      {rows.map((r) => (
        <li key={r.name} className="grid grid-cols-[minmax(80px,38%)_minmax(0,1fr)_auto] items-center gap-2" title={`${r.name}: ${num(r.count)}`}>
          <span className="truncate text-ink-2">{r.name || "Tidak diisi"}</span>
          <span className="h-3">
            <span className="block h-full rounded-r-[4px] bg-chart-sent" style={{ width: `${(r.count / max) * 100}%` }} />
          </span>
          <span className="tabular w-20 text-right">
            {num(r.count)} <span className="text-ink-3">{sum ? percent(r.count / sum) : ""}</span>
          </span>
        </li>
      ))}
    </ul>
  );
}

function Pie({ rows }: { rows: NameCount[] }) {
  const sum = rows.reduce((n, r) => n + r.count, 0);
  let at = 0;
  const arc = (from: number, to: number) => {
    const p = (t: number) => `${50 + 48 * Math.sin(t * 2 * Math.PI)},${50 - 48 * Math.cos(t * 2 * Math.PI)}`;
    return to - from >= 1 ? "M50,2A48,48 0 1 1 49.99,2Z" : `M50,50L${p(from)}A48,48 0 ${to - from > 0.5 ? 1 : 0} 1 ${p(to)}Z`;
  };
  return (
    <div className="flex flex-wrap items-center gap-6">
      <svg viewBox="0 0 100 100" className="size-32" role="img" aria-label={rows.map((r) => `${r.name} ${r.count}`).join(", ")}>
        {rows.map((r, i) => {
          const from = at;
          at += sum ? r.count / sum : 0;
          return r.count ? (
            <path key={r.name} d={arc(from, at)} fill={SLICES[i]} stroke="var(--color-surface)" strokeWidth={1.5}>
              <title>{`${r.name}: ${num(r.count)}`}</title>
            </path>
          ) : null;
        })}
      </svg>
      <ul className="space-y-1">
        {rows.map((r, i) => (
          <li key={r.name} className="flex items-center gap-2">
            <span className="size-2.5 rounded-[2px]" style={{ background: SLICES[i] }} />
            {r.name}
            <span className="tabular text-ink-3">
              {num(r.count)} · {percent(sum ? r.count / sum : 0)}
            </span>
          </li>
        ))}
      </ul>
    </div>
  );
}

const W = 720;
const H = 170;
const PAD = { left: 30, right: 8, top: 10, bottom: 20 };

function TrendLine({ data }: { data: Analytics["trend"] }) {
  const [hover, setHover] = useState<number | null>(null);
  const [table, setTable] = useState(false);
  const max = Math.max(1, ...data.map((d) => Math.max(d.responses, d.views)));
  const step = Math.pow(10, Math.floor(Math.log10(max)));
  const top = Math.max(2, Math.ceil(max / step) * step);
  const x = (i: number) => PAD.left + (data.length < 2 ? 0.5 : i / (data.length - 1)) * (W - PAD.left - PAD.right);
  const y = (v: number) => PAD.top + (1 - v / top) * (H - PAD.top - PAD.bottom);
  const line = (k: "responses" | "views") => data.map((d, i) => `${i ? "L" : "M"}${x(i)},${y(d[k])}`).join("");
  const p = hover === null ? null : data[hover];
  return (
    <section>
      <div className="flex items-center gap-4 pb-2">
        <h2 className="font-medium">Tren harian</h2>
        <span className="inline-flex items-center gap-1.5 text-sm text-ink-2">
          <span className="h-0.5 w-3 bg-chart-sent" />
          Jawaban
        </span>
        <span className="inline-flex items-center gap-1.5 text-sm text-ink-2">
          <span className="h-0.5 w-3 bg-chart-reply" />
          Dibuka
        </span>
        <button className="ml-auto text-sm text-ink-3 hover:text-ink" onClick={() => setTable(!table)}>
          {table ? "Lihat grafik" : "Lihat angka"}
        </button>
      </div>
      {table ? (
        <div className="max-h-[220px] overflow-auto">
          <table className="w-full text-left">
            <thead className="text-ink-3">
              <tr>
                <th className="py-1 font-normal">Tanggal</th>
                <th className="py-1 text-right font-normal">Jawaban</th>
                <th className="py-1 text-right font-normal">Dibuka</th>
              </tr>
            </thead>
            <tbody className="tabular">
              {data.map((d) => (
                <tr key={d.day} className="border-t border-line">
                  <td className="py-1">{formatDate(d.day)}</td>
                  <td className="py-1 text-right">{num(d.responses)}</td>
                  <td className="py-1 text-right">{num(d.views)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : (
        <div className="relative">
          <svg
            viewBox={`0 0 ${W} ${H}`}
            className="w-full"
            role="img"
            aria-label={`Tren ${data.length} hari: jawaban dan jumlah dibuka`}
            onMouseLeave={() => setHover(null)}
            onMouseMove={(e) => {
              const b = e.currentTarget.getBoundingClientRect();
              const at = (((e.clientX - b.left) / b.width) * W - PAD.left) / (W - PAD.left - PAD.right);
              setHover(Math.min(data.length - 1, Math.max(0, Math.round(at * (data.length - 1)))));
            }}
          >
            {[0, top / 2, top].map((v) => (
              <g key={v}>
                <line x1={PAD.left} x2={W - PAD.right} y1={y(v)} y2={y(v)} stroke="var(--color-line)" />
                <text x={PAD.left - 6} y={y(v) + 3} textAnchor="end" fontSize={10} fill="var(--color-ink-3)">
                  {num(v)}
                </text>
              </g>
            ))}
            {hover !== null && <line x1={x(hover)} x2={x(hover)} y1={PAD.top} y2={H - PAD.bottom} stroke="var(--color-line-strong)" />}
            <path d={line("views")} fill="none" stroke="var(--color-chart-reply)" strokeWidth={2} strokeLinejoin="round" />
            <path d={line("responses")} fill="none" stroke="var(--color-chart-sent)" strokeWidth={2} strokeLinejoin="round" />
            {p && hover !== null && (
              <>
                <circle cx={x(hover)} cy={y(p.views)} r={4} fill="var(--color-chart-reply)" stroke="var(--color-surface)" strokeWidth={2} />
                <circle cx={x(hover)} cy={y(p.responses)} r={4} fill="var(--color-chart-sent)" stroke="var(--color-surface)" strokeWidth={2} />
              </>
            )}
            {[0, Math.floor(data.length / 2), data.length - 1]
              .filter((v, i, a) => v >= 0 && a.indexOf(v) === i)
              .map((i) => (
                <text key={i} x={x(i)} y={H - 4} textAnchor={i === 0 ? "start" : i === data.length - 1 ? "end" : "middle"} fontSize={10} fill="var(--color-ink-3)">
                  {formatDate(data[i].day)}
                </text>
              ))}
          </svg>
          {p && hover !== null && (
            <div className="pointer-events-none absolute top-0 rounded-[5px] border border-line bg-surface px-2 py-1 whitespace-nowrap" style={{ left: `${(x(hover) / W) * 100}%`, transform: `translateX(${hover > data.length / 2 ? "-108%" : "8%"})` }}>
              <div className="font-medium">{formatDate(p.day)}</div>
              <div className="tabular text-ink-2">
                {num(p.responses)} jawaban · dibuka {num(p.views)} kali
              </div>
            </div>
          )}
        </div>
      )}
    </section>
  );
}

function FieldChart({ f }: { f: FieldStats }) {
  const canPie = ["multiple_choice", "dropdown", "consent"].includes(f.type) && (f.options?.length ?? 9) <= SLICES.length;
  const [pie, setPie] = useState(false);
  return (
    <li className="py-5">
      <div className="mb-2 flex flex-wrap items-baseline gap-x-3">
        <h3 className="font-medium">{f.label || "Tanpa judul"}</h3>
        <span className="text-sm text-ink-3">
          {num(f.answered)} menjawab{f.removed ? " · pertanyaan sudah dihapus dari formulir" : ""}
        </span>
        {canPie && f.answered > 0 && (
          <button className="ml-auto text-sm text-ink-3 hover:text-ink" onClick={() => setPie(!pie)}>
            {pie ? "Lihat batang" : "Lihat lingkaran"}
          </button>
        )}
      </div>
      {!f.answered ? (
        <p className="text-ink-3">Belum ada jawaban.</p>
      ) : (
        <>
          {f.numbers && (
            <p className="mb-2 text-ink-2">
              Rata-rata <strong className="tabular text-ink">{num(f.numbers.mean)}</strong> · median {num(f.numbers.median)} · terendah {num(f.numbers.min)} · tertinggi {num(f.numbers.max)}
            </p>
          )}
          {f.options && (pie && canPie ? <Pie rows={f.options} /> : <Bars rows={f.options} total={f.answered} />)}
          {f.rows && (
            <div className="overflow-x-auto">
              <table className="w-full text-left">
                <thead className="text-ink-3">
                  <tr>
                    <th className="py-1 font-normal" />
                    {f.rows[0]?.options.map((o) => (
                      <th key={o.name} className="px-2 py-1 text-right font-normal">
                        {o.name}
                      </th>
                    ))}
                  </tr>
                </thead>
                <tbody className="tabular">
                  {f.rows.map((r) => (
                    <tr key={r.row} className="border-t border-line">
                      <th className="py-1 font-normal">{r.row}</th>
                      {r.options.map((o) => (
                        <td key={o.name} className="px-2 py-1 text-right">
                          {num(o.count)}
                        </td>
                      ))}
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
          {f.samples && f.samples.length > 0 && (
            <ul className="space-y-1">
              {f.samples.map((s, i) => (
                <li key={i} className="selectable rounded-[5px] bg-paper px-2.5 py-1.5 break-words">
                  {s}
                </li>
              ))}
            </ul>
          )}
        </>
      )}
    </li>
  );
}

function Fact({ label, value, sub }: { label: string; value: string; sub?: string }) {
  return (
    <div>
      <div className="tabular text-xl font-semibold">{value}</div>
      <div className="text-ink-2">{label}</div>
      {sub && <div className="text-sm text-ink-3">{sub}</div>}
    </div>
  );
}

const AI_STATUS: Record<string, string> = { pending: "Menunggu", processing: "Diproses", completed: "Selesai", failed: "Gagal", done: "Berhasil", skipped: "Dilewati" };

/** id 0 = semua formulir. part "fields" hanya sebaran jawaban per pertanyaan. */
export function FormAnalytics({ id, part }: { id: number; part?: "fields" | "numbers" }) {
  const guard = useGuard();
  const [days, setDays] = useState(30);
  const [d, setD] = useState<Analytics | null>(null);
  const [error, setError] = useState("");
  useEffect(() => {
    let live = true;
    guard(forms.analytics(id, days))
      .then((r) => live && setD(r))
      .catch((e) => live && setError(errorText(e)));
    return () => {
      live = false;
    };
  }, [guard, id, days]);
  const groups: [string, NameCount[] | undefined][] = d ? [["Per formulir", d.by_form], ["Per produk", d.by_product], ["Per campaign", d.by_campaign], ["Per sumber leads", d.by_lead_source], ["Per jalur", d.by_channel], ["Workflow", d.workflow?.map((x) => ({ ...x, name: AI_STATUS[x.name] ?? x.name }))], ["Analisis AI", d.ai?.map((x) => ({ ...x, name: AI_STATUS[x.name] ?? x.name }))]] : [];
  return (
    <div className="space-y-8 pb-16">
      <Failure>{error}</Failure>
      {d && part !== "fields" && (
        <>
          <div className="grid grid-cols-2 gap-x-6 gap-y-5 sm:grid-cols-3 lg:grid-cols-4">
            {!id && <Fact label="Formulir" value={num(d.total_forms)} sub={`${num(d.published_forms)} terbit`} />}
            <Fact label="Jawaban" value={num(d.total_responses)} sub={d.identified_responses ? `${num(d.unique_identified_respondents)} orang dikenal dari ${num(d.identified_responses)} jawaban` : "Pengisi tidak dikenali"} />
            <Fact label="Dibuka" value={num(d.views)} sub={d.preview_bot_views ? `belum termasuk ${num(d.preview_bot_views)} pratinjau otomatis` : undefined} />
            <Fact label="Dibuka lalu diisi" value={percent(d.conversion_rate)} />
            <Fact label="Link personal" value={num(d.links_created)} sub={`${num(d.links_sent)} terkirim · ${num(d.links_opened)} dibuka · ${num(d.links_submitted)} diisi`} />
            <Fact label="Link personal diisi" value={percent(d.link_conversion_rate)} />
            <Fact label="Workflow berhasil" value={percent(d.workflow_success_rate)} />
          </div>
          <div className="space-y-3">
            <NativeSelect aria-label="Rentang tren" className="w-auto" value={days} onChange={(e) => setDays(Number(e.target.value))}>
              {[7, 30, 90, 365].map((n) => (
                <option key={n} value={n}>
                  Tren {n} hari terakhir
                </option>
              ))}
            </NativeSelect>
            <TrendLine data={d.trend} />
          </div>
          <div className="grid gap-8 lg:grid-cols-2">
            {groups
              .filter(([, r]) => r?.length)
              .map(([t, r]) => (
                <section key={t}>
                  <h2 className="mb-2 font-medium">{t}</h2>
                  <Bars rows={r!} />
                </section>
              ))}
          </div>
        </>
      )}
      {d && part !== "numbers" && d.fields && (
        <ul className={cn("divide-y divide-line", part !== "fields" && "border-t border-line")}>
          {d.fields.map((f) => (
            <FieldChart key={f.field_id} f={f} />
          ))}
          {!d.fields.length && <li className="py-6 text-ink-3">Belum ada jawaban.</li>}
        </ul>
      )}
    </div>
  );
}
