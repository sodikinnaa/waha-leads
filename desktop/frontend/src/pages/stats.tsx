import { ChevronLeft, ChevronRight, RefreshCw } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import { Button } from "@/components/ui/button";
import { NativeSelect } from "@/components/ui/input";
import { api, statusLabel, type Account, type DayPoint, type Stats } from "@/lib/api";
import { accountLabel, useAccounts } from "@/lib/accounts";
import { useGuard } from "@/lib/session";
import { addDays, cn, formatDate, formatPhone, todayWIB } from "@/lib/utils";

const TREND_DAYS = [7, 14, 30];

/** Pemilih nomor WA. Tanpa opsi "belum dipegang": di sini yang dihitung adalah
 *  kiriman dan balasan, yang selalu lewat salah satu nomor. */
function NumberPicker({
  accounts,
  value,
  onChange,
}: {
  accounts: Account[];
  value: { server: string; session: string };
  onChange: (v: { server: string; session: string }) => void;
}) {
  const multiServer = new Set(accounts.map((a) => a.server)).size > 1;
  return (
    <NativeSelect
      aria-label="Filter nomor WA"
      className="w-52"
      value={value.session ? `${value.server}/${value.session}` : ""}
      onChange={(e) => {
        const v = e.target.value;
        if (!v) return onChange({ server: "", session: "" });
        const i = v.indexOf("/");
        onChange({ server: v.slice(0, i), session: v.slice(i + 1) });
      }}
    >
      <option value="">Semua nomor WA</option>
      {accounts.map((a) => (
        <option key={a.server + "/" + a.session} value={`${a.server}/${a.session}`}>
          {accountLabel(accounts, a.server, a.session)}
          {multiServer ? ` (${a.server})` : a.phone ? ` (${a.session})` : ""}
        </option>
      ))}
    </NativeSelect>
  );
}

const jam = (iso?: string) =>
  iso ? new Date(iso).toLocaleTimeString("id-ID", { hour: "2-digit", minute: "2-digit", timeZone: "Asia/Jakarta" }) : "—";

/** Satu angka besar dengan keterangan di bawahnya. Bukan grafik: satu angka
 *  memang lebih cepat dibaca daripada dibuatkan diagram. */
function Tile({ label, value, sub, tone }: { label: string; value: number; sub?: string; tone?: "danger" | "muted" }) {
  return (
    <div className="min-w-0 flex-1 border-r border-line px-4 py-3 last:border-r-0">
      <div className="text-ink-3">{label}</div>
      <div className={cn("tabular text-[26px] leading-tight font-semibold", tone === "danger" && value > 0 && "text-danger", tone === "muted" && "text-ink-2")}>
        {value}
      </div>
      {sub && <div className="truncate text-sm text-ink-3">{sub}</div>}
    </div>
  );
}

/** Batang dengan ujung atas membulat, menempel ke garis dasar. */
function barPath(x: number, y: number, w: number, h: number) {
  if (h <= 0) return "";
  const r = Math.min(3, w / 2, h);
  return `M${x},${y + h}L${x},${y + r}Q${x},${y} ${x + r},${y}L${x + w - r},${y}Q${x + w},${y} ${x + w},${y + r}L${x + w},${y + h}Z`;
}

const W = 720;
const H = 180;
const PAD = { left: 30, right: 6, top: 10, bottom: 18 };

/** Tren harian: terkirim vs balasan. Satu sumbu, dua deret, satuan sama
 *  (jumlah pesan), jadi tidak perlu dan tidak boleh dua skala. */
function Trend({
  series,
  days,
  onDays,
  totals,
}: {
  series: DayPoint[];
  days: number;
  onDays: (n: number) => void;
  totals: Stats["totals"];
}) {
  const [hover, setHover] = useState<number | null>(null);
  const [table, setTable] = useState(false);

  const max = Math.max(1, ...series.map((d) => Math.max(d.sent, d.replies)));
  // Batas atas dibulatkan ke angka genap: ada ruang di atas batang tertinggi
  // dan garis bantu tengahnya jatuh di angka bulat.
  const step = max <= 10 ? 2 : max <= 40 ? 4 : max <= 100 ? 20 : 50;
  const top = Math.max(step, Math.ceil((max + 0.5) / step) * step);
  const plotW = W - PAD.left - PAD.right;
  const plotH = H - PAD.top - PAD.bottom;
  const band = plotW / Math.max(series.length, 1);
  const barW = Math.max(3, Math.min(13, (band - 10) / 2 - 1));
  const yOf = (v: number) => PAD.top + plotH - (v / top) * plotH;
  // Tiga garis bantu saja supaya latar tidak ramai.
  const ticks = [0, Math.round(top / 2), top].filter((v, i, a) => a.indexOf(v) === i);
  const point = hover === null ? null : series[hover];

  return (
    <section className="border-b border-line px-4 py-3">
      <div className="flex items-center gap-4 pb-1">
        <h2 className="font-medium">Tren</h2>
        <div className="flex items-center gap-1 text-sm text-ink-3">
          {TREND_DAYS.map((d) => (
            <button
              key={d}
              onClick={() => onDays(d)}
              className={cn("rounded-[4px] px-1.5", days === d ? "bg-surface font-medium text-ink shadow-[0_0_0_1px_var(--color-line)]" : "hover:text-ink")}
            >
              {d} hari
            </button>
          ))}
        </div>
        <div className="flex items-center gap-3 text-sm text-ink-2">
          <span className="inline-flex items-center gap-1.5">
            <span className="size-2 rounded-[2px] bg-chart-sent" />
            Terkirim
          </span>
          <span className="inline-flex items-center gap-1.5">
            <span className="size-2 rounded-[2px] bg-chart-reply" />
            Balasan masuk
          </span>
        </div>
        <button className="ml-auto text-sm text-ink-3 hover:text-ink" onClick={() => setTable((v) => !v)}>
          {table ? "Lihat grafik" : "Lihat angka"}
        </button>
      </div>

      {/* Angka ringkas sepanjang rentang. "Leads membalas" dihitung unik di
          server, jadi bukan penjumlahan kolom harian di bawah. */}
      <div className="flex flex-wrap items-baseline gap-x-5 gap-y-1 pb-2 text-ink-2">
        <span>
          <span className="tabular text-base font-semibold text-ink">{totals.sent}</span> terkirim
        </span>
        <span>
          <span className="tabular text-base font-semibold text-ink">{totals.repliers}</span> leads membalas
        </span>
        <span>
          <span className="tabular text-base font-semibold text-ink">{totals.replies}</span> total pesan balasan
        </span>
        {totals.failed > 0 && (
          <span>
            <span className="tabular text-base font-semibold text-danger">{totals.failed}</span> gagal
          </span>
        )}
        {totals.sent > 0 && (
          <span className="text-ink-3">
            {Math.round((totals.repliers / totals.sent) * 100)}% dari yang dikirim membalas
          </span>
        )}
      </div>

      {table ? (
        <div className="max-h-[200px] overflow-auto">
          <table className="w-full text-left">
            <thead className="sticky top-0 bg-surface text-ink-3">
              <tr>
                <th className="py-1 font-normal">Tanggal</th>
                <th className="py-1 text-right font-normal">Terkirim</th>
                <th className="py-1 text-right font-normal">Gagal</th>
                <th className="py-1 text-right font-normal">Leads membalas</th>
                <th className="py-1 text-right font-normal">Pesan balasan</th>
              </tr>
            </thead>
            <tbody className="tabular">
              {series.map((d) => (
                <tr key={d.day} className="border-t border-line">
                  <td className="py-1">{formatDate(d.day)}</td>
                  <td className="py-1 text-right">{d.sent}</td>
                  <td className={cn("py-1 text-right", d.failed > 0 && "text-danger")}>{d.failed || "—"}</td>
                  <td className="py-1 text-right">{d.repliers}</td>
                  <td className="py-1 text-right">{d.replies}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : (
        <div className="relative">
          <svg viewBox={`0 0 ${W} ${H}`} className="w-full" role="img" aria-label={`Tren ${series.length} hari: pesan terkirim dan balasan masuk`}>
            {ticks.map((v) => (
              <g key={v}>
                <line x1={PAD.left} x2={W - PAD.right} y1={yOf(v)} y2={yOf(v)} stroke="var(--color-line)" strokeWidth={1} />
                <text x={PAD.left - 6} y={yOf(v) + 3} textAnchor="end" className="tabular" fontSize={10} fill="var(--color-ink-3)">
                  {v}
                </text>
              </g>
            ))}
            {series.map((d, i) => {
              const cx = PAD.left + i * band + band / 2;
              return (
                <g key={d.day}>
                  {/* Batang terkirim & balasan, dipisah celah 2px. */}
                  <path d={barPath(cx - barW - 1, yOf(d.sent), barW, PAD.top + plotH - yOf(d.sent))} fill="var(--color-chart-sent)" />
                  <path d={barPath(cx + 1, yOf(d.replies), barW, PAD.top + plotH - yOf(d.replies))} fill="var(--color-chart-reply)" />
                  {/* Sasaran hover selebar hari, lebih besar dari batangnya. */}
                  <rect
                    x={PAD.left + i * band}
                    y={PAD.top}
                    width={band}
                    height={plotH}
                    fill="transparent"
                    onMouseEnter={() => setHover(i)}
                    onMouseLeave={() => setHover((h) => (h === i ? null : h))}
                  />
                  {(i === 0 || i === series.length - 1 || i === Math.floor(series.length / 2)) && (
                    <text x={cx} y={H - 4} textAnchor="middle" fontSize={10} fill="var(--color-ink-3)">
                      {formatDate(d.day)}
                    </text>
                  )}
                </g>
              );
            })}
          </svg>
          {point && (
            <div
              className="pointer-events-none absolute top-0 z-10 -translate-x-1/2 rounded-[5px] border border-line bg-surface px-2 py-1 whitespace-nowrap shadow-[0_2px_8px_rgba(0,0,0,0.08)]"
              style={{ left: `${((PAD.left + (hover! + 0.5) * band) / W) * 100}%` }}
            >
              <div className="font-medium">{formatDate(point.day)}</div>
              <div className="tabular text-ink-2">
                {point.sent} terkirim · {point.repliers} leads membalas ({point.replies} pesan)
                {point.failed > 0 && <span className="text-danger"> · {point.failed} gagal</span>}
              </div>
            </div>
          )}
        </div>
      )}
    </section>
  );
}

const FUNNEL_FILL = ["#86c3a8", "#5aad87", "#3a9a6f", "#1f8a5b", "#0f5c4c"];

/** Corong kumulatif. Panjang batang = jumlah leads; satu rona menggelap
 *  ke arah deal, jadi urutan tahapnya ikut terbaca. */
function FunnelBars({ f, session }: { f: Stats["funnel"]; session: string }) {
  const stages = [
    { label: "Semua leads", value: f.total },
    { label: "Sudah dichat", value: f.dichat },
    { label: "Membalas", value: f.membalas },
    { label: "Minat", value: f.minat },
    { label: "Deal", value: f.deal },
  ];
  const total = Math.max(1, f.total);
  return (
    <section className="border-b border-line px-4 py-3">
      <h2 className="pb-2 font-medium">
        Corong leads
        {session && <span className="pl-2 font-normal text-ink-3">hanya leads yang dipegang nomor ini</span>}
      </h2>
      <div className="space-y-1.5">
        {stages.map((s, i) => {
          const prev = i === 0 ? s.value : stages[i - 1].value;
          return (
            <div key={s.label} className="flex items-center gap-3">
              <div className="w-28 shrink-0 text-ink-2">{s.label}</div>
              <div className="h-4 min-w-0 flex-1">
                <div className="h-full rounded-[3px]" style={{ width: `${(s.value / total) * 100}%`, background: FUNNEL_FILL[i] }} />
              </div>
              <div className="tabular w-10 shrink-0 text-right font-medium">{s.value}</div>
              <div className="tabular w-20 shrink-0 text-right text-sm text-ink-3">
                {i === 0 ? "" : prev > 0 ? `${Math.round((s.value / prev) * 100)}% dari atas` : "—"}
              </div>
            </div>
          );
        })}
      </div>
      <div className="pt-2 text-sm text-ink-3">
        {f.tidak_minat} leads menyatakan tidak minat. Sisa belum dichat: {f.status?.belum_dichat ?? 0}.
      </div>
    </section>
  );
}

export function StatsPage() {
  const guard = useGuard();
  const accounts = useAccounts();
  const [day, setDay] = useState(todayWIB());
  const [days, setDays] = useState(14);
  const [acc, setAcc] = useState({ server: "", session: "" });
  const [s, setS] = useState<Stats | null>(null);
  const [error, setError] = useState("");

  const load = useCallback(async () => {
    try {
      const out = await guard(api.Stats(day, days, acc.server, acc.session));
      if (out) setS(out);
      setError("");
    } catch (e) {
      setError(String(e));
    }
  }, [guard, day, days, acc]);

  useEffect(() => {
    load();
  }, [load]);

  const today = todayWIB();
  const t = s?.today;
  const dateLabel = new Date(day + "T00:00:00Z").toLocaleDateString("id-ID", {
    weekday: "long",
    day: "numeric",
    month: "long",
    timeZone: "UTC",
  });

  return (
    <div className="flex h-full min-w-0 flex-col">
      <header className="flex items-baseline gap-3 border-b border-line px-4 pt-4 pb-3">
        <h1 className="text-xl font-semibold">Ringkasan</h1>
        <span className="text-ink-3">{day === today ? `Hari ini, ${dateLabel}` : dateLabel}</span>
        <div className="ml-auto flex items-center gap-1 self-center">
          <NumberPicker accounts={accounts} value={acc} onChange={setAcc} />
          <Button size="icon" variant="ghost" title="Hari sebelumnya" onClick={() => setDay((d) => addDays(d, -1))}>
            <ChevronLeft />
          </Button>
          <Button size="icon" variant="ghost" title="Hari berikutnya" disabled={day >= today} onClick={() => setDay((d) => addDays(d, 1))}>
            <ChevronRight />
          </Button>
          {day !== today && (
            <Button size="sm" variant="ghost" onClick={() => setDay(today)}>
              Hari ini
            </Button>
          )}
          <Button size="sm" variant="ghost" onClick={load}>
            <RefreshCw />
            Muat ulang
          </Button>
        </div>
      </header>

      {error && <div className="border-b border-line bg-danger-soft px-4 py-2 text-danger">{error}</div>}

      {s && t && (
        <div className="min-h-0 flex-1 overflow-auto">
          <div className="flex items-center gap-2 border-b border-line px-4 py-2 text-ink-2">
            <span className={cn("size-[7px] rounded-full", s.autosend_active ? "bg-st-minat" : "bg-st-belum")} />
            {s.autosend_enabled ? (s.autosend_active ? "Auto kirim sedang berjalan" : "Auto kirim menyala, di luar jam aktif") : "Auto kirim mati"}
            <span className="text-ink-3">·</span>
            <span>
              <span className="tabular font-medium text-ink">{s.queued}</span> leads di antrian
            </span>
          </div>

          <div className="flex border-b border-line">
            <Tile
              label="Terkirim auto"
              value={t.sent_auto}
              sub={s.capacity_per_day > 0 ? `kapasitas ${s.capacity_per_day}/hari` : "belum ada nomor pengirim"}
            />
            <Tile label="Gagal" value={t.failed_auto} sub="dilewati atau ditunda" tone="danger" />
            <Tile
              label="Balasan masuk"
              value={t.replies}
              sub={`dari ${t.repliers} leads${
                t.sent_auto + t.sent_manual > 0 ? ` · ${Math.round((t.repliers / (t.sent_auto + t.sent_manual)) * 100)}% dari kiriman` : ""
              }`}
            />
            <Tile label="Kirim manual" value={t.sent_manual} sub="dari dashboard atau MCP" tone="muted" />
            <Tile label="Leads baru" value={t.new_leads} sub="impor atau WA masuk" tone="muted" />
          </div>

          {(t.minat > 0 || t.deal > 0 || t.tidak_minat > 0) && (
            <div className="border-b border-line px-4 py-2 text-ink-2">
              Perubahan status hari ini:
              {[
                [t.minat, "minat"],
                [t.deal, "deal"],
                [t.tidak_minat, "tidak_minat"],
              ]
                .filter(([n]) => (n as number) > 0)
                .map(([n, st], i) => (
                  <span key={st as string}>
                    {i > 0 && ","} <span className="font-medium text-ink">{n as number}</span> jadi {statusLabel(st as string).toLowerCase()}
                  </span>
                ))}
              .
            </div>
          )}

          <section className="border-b border-line px-4 py-3">
            <h2 className="pb-2 font-medium">
              Per nomor WhatsApp
              <span className="pl-2 font-normal text-ink-3">semua nomor, agar bisa dibandingkan — klik untuk menyaring</span>
            </h2>
            {s.numbers.length === 0 ? (
              <div className="text-ink-3">Belum ada kiriman dari nomor mana pun pada tanggal ini.</div>
            ) : (
              <table className="w-full text-left">
                <thead className="text-ink-3">
                  <tr>
                    <th className="py-1 font-normal">Nomor</th>
                    <th className="py-1 text-right font-normal">Terkirim</th>
                    <th className="py-1 text-right font-normal">Gagal</th>
                    <th className="py-1 text-right font-normal">Leads membalas</th>
                    <th className="py-1 text-right font-normal">Pesan balasan</th>
                    <th className="py-1 text-right font-normal">Terakhir kirim</th>
                    <th className="py-1 pl-4 font-normal">Error terakhir</th>
                  </tr>
                </thead>
                <tbody>
                  {s.numbers.map((n) => (
                    <tr
                      key={n.server + n.session}
                      onClick={() =>
                        setAcc((v) =>
                          v.session === n.session && v.server === n.server ? { server: "", session: "" } : { server: n.server, session: n.session },
                        )
                      }
                      className={cn(
                        "cursor-pointer border-t border-line hover:bg-paper",
                        acc.session === n.session && acc.server === n.server && "bg-paper font-medium",
                      )}
                    >
                      <td className="py-1">{accountLabel(accounts, n.server, n.session)}</td>
                      <td className="tabular py-1 text-right font-medium">{n.sent}</td>
                      <td className={cn("tabular py-1 text-right", n.failed > 0 && "text-danger")}>{n.failed || "—"}</td>
                      <td className="tabular py-1 text-right">{n.repliers || "—"}</td>
                      <td className="tabular py-1 text-right text-ink-2">{n.replies || "—"}</td>
                      <td className="tabular py-1 text-right text-ink-2">{jam(n.last_sent)}</td>
                      <td className="max-w-0 truncate py-1 pl-4 text-ink-3" title={n.last_error}>
                        {n.last_error || "—"}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
          </section>

          <Trend series={s.series} days={days} onDays={setDays} totals={s.totals} />

          <FunnelBars f={s.funnel} session={acc.session} />

          <section className="px-4 py-3">
            <h2 className="pb-2 font-medium">Kegagalan terakhir</h2>
            {s.failures.length === 0 ? (
              <div className="text-ink-3">Belum ada kegagalan tercatat.</div>
            ) : (
              <ul className="space-y-1">
                {s.failures.map((f, i) => (
                  <li key={i} className="flex gap-3 border-t border-line py-1 first:border-t-0">
                    <span className="tabular w-24 shrink-0 text-ink-3">
                      {formatDate(f.at.slice(0, 10))} {jam(f.at)}
                    </span>
                    <span className="w-44 shrink-0 truncate">
                      {f.name || (f.phone ? formatPhone(f.phone) : "—")}
                      {f.name && f.phone && <span className="text-ink-3"> · {formatPhone(f.phone)}</span>}
                    </span>
                    <span className="min-w-0 flex-1 text-ink-2">{f.detail}</span>
                  </li>
                ))}
              </ul>
            )}
          </section>
        </div>
      )}
    </div>
  );
}
