import { useCallback, useEffect, useState } from "react";
import { Button } from "@/components/ui/button";
import { NativeSelect } from "@/components/ui/input";
import { api, errorText, type AIUsageRow, type AuditEntry } from "@/lib/api";
import { useGuard } from "@/lib/session";
import { formatDateTime } from "@/lib/utils";

const PURPOSE: Record<string, string> = { analisis: "Analisis leads", draft: "Draft follow up", coba_persona: "Coba persona", auto_balas: "Auto balas", coba_auto_balas: "Coba auto balas", tes: "Tes penyedia", analisis_form: "Analisis formulir" };
const ACTOR: Record<string, string> = { dashboard: "Dashboard", mcp: "MCP", "mcp-admin": "MCP admin", chatgpt: "ChatGPT", sistem: "Sistem", workflow: "Workflow formulir" };
const num = (n: number) => n.toLocaleString("id-ID");
const usd = (n: number) => "$" + n.toLocaleString("en-US", { minimumFractionDigits: 2, maximumFractionDigits: 4 });

/** Biaya dan keandalan AI, dan siapa mengubah apa. */
export function AuditPage() {
  const guard = useGuard();
  const [days, setDays] = useState(30);
  const [rows, setRows] = useState<AIUsageRow[] | null>(null);
  const [log, setLog] = useState<AuditEntry[] | null>(null);
  const [more, setMore] = useState(true);
  const [error, setError] = useState("");

  useEffect(() => {
    guard(api.AIUsage(days))
      .then((r) => setRows(r.rows ?? []))
      .catch((e) => setError(errorText(e)));
  }, [guard, days]);
  const loadLog = useCallback(
    (before: number) =>
      guard(api.AuditLog(before))
        .then((r) => {
          const list = r.entries ?? [];
          setLog((old) => (before ? [...(old ?? []), ...list] : list));
          setMore(list.length === 100);
        })
        .catch((e) => setError(errorText(e))),
    [guard],
  );
  useEffect(() => {
    void loadLog(0);
  }, [loadLog]);

  const total = (rows ?? []).reduce((t, r) => ({ cost: t.cost + r.cost_usd, unpriced: t.unpriced + r.unpriced }), { cost: 0, unpriced: 0 });
  return (
    <div className="flex h-full min-w-0 flex-col">
      <header className="flex items-center gap-3 border-b border-line px-4 pt-4 pb-3">
        <h1 className="text-xl font-semibold">Biaya AI &amp; audit</h1>
      </header>
      {error && <div className="border-b border-line bg-danger-soft px-4 py-2 text-danger">{error}</div>}
      <div className="min-h-0 flex-1 space-y-6 overflow-y-auto p-4">
        <section>
          <div className="mb-2 flex items-center gap-3">
            <h2 className="font-semibold">Pemakaian AI</h2>
            <NativeSelect aria-label="Rentang" value={days} onChange={(e) => setDays(Number(e.target.value))}>
              <option value={1}>24 jam terakhir</option>
              <option value={7}>7 hari terakhir</option>
              <option value={30}>30 hari terakhir</option>
              <option value={90}>90 hari terakhir</option>
            </NativeSelect>
            {rows && rows.length > 0 && <span className="tabular font-medium">{usd(total.cost)}</span>}
            {total.unpriced > 0 && <span className="text-sm text-warn">{num(total.unpriced)} permintaan belum terhitung karena harga tokennya belum diisi di Penyedia AI</span>}
          </div>
          {rows?.length === 0 && <p className="text-ink-3">Belum ada pemakaian.</p>}
          {rows && rows.length > 0 && (
            <table className="tabular w-full border-collapse text-left">
              <thead className="text-sm text-ink-3">
                <tr className="border-b border-line">
                  <th className="py-1.5 pr-2 font-medium">Untuk</th>
                  <th className="px-2 py-1.5 font-medium">Penyedia dan model</th>
                  <th className="px-2 py-1.5 text-right font-medium">Permintaan</th>
                  <th className="px-2 py-1.5 text-right font-medium">Error</th>
                  <th className="px-2 py-1.5 text-right font-medium">Token masuk / keluar</th>
                  <th className="px-2 py-1.5 text-right font-medium">Rata-rata waktu</th>
                  <th className="py-1.5 pl-2 text-right font-medium">Biaya</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((r) => (
                  <tr key={r.purpose + r.provider + r.model} className="border-b border-line/70">
                    <td className="py-1.5 pr-2">{PURPOSE[r.purpose] ?? r.purpose}</td>
                    <td className="px-2 py-1.5">
                      {r.provider} <span className="font-mono text-sm text-ink-3">{r.model}</span>
                    </td>
                    <td className="px-2 py-1.5 text-right">{num(r.calls)}</td>
                    <td className={r.errors ? "px-2 py-1.5 text-right text-danger" : "px-2 py-1.5 text-right"}>{num(r.errors)}</td>
                    <td className="px-2 py-1.5 text-right">
                      {num(r.tokens_in)} / {num(r.tokens_out)}
                    </td>
                    <td className="px-2 py-1.5 text-right">{(r.latency_ms / 1000).toLocaleString("id-ID", { maximumFractionDigits: 1 })} dtk</td>
                    <td className="py-1.5 pl-2 text-right">{r.unpriced > 0 && r.cost_usd === 0 ? <span className="text-ink-3">Belum diketahui</span> : usd(r.cost_usd)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </section>
        <section>
          <h2 className="font-semibold">Audit log</h2>
          <p className="mb-2 text-sm text-ink-3">Tindakan yang mengubah data, disimpan satu tahun. Isi pesan dan API key tidak dicatat.</p>
          {log?.length === 0 && <p className="text-ink-3">Belum ada catatan.</p>}
          {log && log.length > 0 && (
            <table className="w-full border-collapse text-left">
              <tbody>
                {log.map((e) => (
                  <tr key={e.id} className="border-b border-line/70">
                    <td className="tabular w-44 py-1.5 pr-2 text-ink-2">{formatDateTime(e.ts)}</td>
                    <td className="w-28 px-2 py-1.5">{ACTOR[e.actor] ?? e.actor}</td>
                    <td className="selectable px-2 py-1.5 font-mono text-sm break-all">
                      {e.action} <span className="text-ink-3">{e.target}</span>
                    </td>
                    <td className={e.ok ? "py-1.5 pl-2 text-right text-ink-3" : "py-1.5 pl-2 text-right text-danger"}>
                      {e.ok ? "" : "Gagal "}
                      {e.detail}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
          {log && more && log.length > 0 && (
            <Button className="mt-3" onClick={() => void loadLog(log[log.length - 1].id)}>
              Muat yang lebih lama
            </Button>
          )}
        </section>
      </div>
    </div>
  );
}
