import { RefreshCw } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import { LeadPanel } from "@/components/lead-panel";
import { LeadsTable } from "@/components/leads-table";
import { Button } from "@/components/ui/button";
import { api, type Lead } from "@/lib/api";
import { ALL, AccountFilterSelect, accountLabel, useAccounts } from "@/lib/accounts";
import { useGuard } from "@/lib/session";
import { daysOverdue, todayWIB } from "@/lib/utils";

export function FollowupsPage({ onCount }: { onCount: (n: number) => void }) {
  const guard = useGuard();
  const [leads, setLeads] = useState<Lead[] | null>(null);
  const [selected, setSelected] = useState<number>();
  const [error, setError] = useState("");
  const [acc, setAcc] = useState(ALL);
  const accounts = useAccounts();

  const load = useCallback(async () => {
    try {
      const l = (await guard(api.Followups(acc.server, acc.session))) ?? [];
      setLeads(l);
      if (!acc.session) onCount(l.length);
      setError("");
    } catch (e) {
      setError(String(e));
    }
  }, [guard, onCount, acc]);

  useEffect(() => {
    load();
  }, [load]);

  const late = leads?.filter((l) => daysOverdue(l.next_followup) > 0).length ?? 0;
  const dateLabel = new Date().toLocaleDateString("id-ID", {
    weekday: "long",
    day: "numeric",
    month: "long",
    timeZone: "Asia/Jakarta",
  });

  return (
    <div className="flex h-full min-w-0">
      <div className="flex min-w-0 flex-1 flex-col">
        <header className="flex items-baseline gap-3 border-b border-line px-4 pt-4 pb-3">
          <h1 className="text-xl font-semibold">Follow up hari ini</h1>
          <span className="text-ink-3">{dateLabel}</span>
          <AccountFilterSelect className="ml-auto w-52 self-center" accounts={accounts} value={acc} onChange={setAcc} />
          <Button className="self-center" size="sm" variant="ghost" onClick={load}>
            <RefreshCw />
            Muat ulang
          </Button>
        </header>
        {leads && leads.length > 0 && (
          <div className="border-b border-line px-4 py-2 text-ink-2">
            <span className="font-medium text-ink">{leads.length} leads</span> perlu dihubungi
            {late > 0 && (
              <>
                , <span className="font-medium text-danger">{late} sudah lewat jadwal</span>
              </>
            )}
            .
          </div>
        )}
        {error && <div className="border-b border-line bg-danger-soft px-4 py-2 text-danger">{error}</div>}
        <div className="min-h-0 flex-1 overflow-y-auto">
          {leads && (
            <LeadsTable
              leads={leads}
              selectedId={selected}
              onSelect={setSelected}
              numberLabel={(l) => accountLabel(accounts, l.wa_server, l.wa_session)}
              empty={
                acc.session
                  ? "Tidak ada jadwal follow up untuk nomor ini."
                  : `Tidak ada jadwal follow up sampai ${todayWIB()}. Atur jadwal dari halaman Leads.`
              }
            />
          )}
        </div>
      </div>
      {selected && (
        <LeadPanel
          id={selected}
          accounts={accounts}
          onClose={() => setSelected(undefined)}
          onChanged={(l) => setLeads((ls) => ls?.map((x) => (x.id === l.id ? l : x)) ?? null)}
        />
      )}
    </div>
  );
}
