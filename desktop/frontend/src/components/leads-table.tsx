import type { Lead } from "@/lib/api";
import { cn, daysOverdue, formatDate, formatPhone, relativeTime } from "@/lib/utils";
import { LabelPill } from "@/lib/labels";
import { StatusDot } from "./status";

function WACheckCell({ lead }: { lead: Lead }) {
  if (lead.wa_check === "ok") return <span className="text-accent">✓ Valid</span>;
  if (lead.wa_check === "invalid")
    return (
      <span className="font-medium text-danger" title="Nomor tidak terdaftar di WhatsApp">
        ✕ Tidak valid
      </span>
    );
  return <span className="text-ink-3">Belum dicek</span>;
}

function FollowupCell({ ymd }: { ymd: string }) {
  if (!ymd) return <span className="text-ink-3">–</span>;
  const late = daysOverdue(ymd);
  if (late > 0) return <span className="font-medium text-danger">{formatDate(ymd)} · telat {late} hari</span>;
  if (late === 0) return <span className="font-medium text-warn">Hari ini</span>;
  return <span>{formatDate(ymd)}</span>;
}

export function LeadsTable({
  leads,
  selectedId,
  onSelect,
  empty,
  numberLabel,
  picked,
  onPick,
  onPickAll,
}: {
  leads: Lead[];
  selectedId?: number;
  onSelect: (id: number) => void;
  empty: string;
  /** Label nomor WA pemegang leads (nomor HP / nama sesi). */
  numberLabel: (l: Lead) => string;
  /** Kalau diisi, tabel menampilkan kolom centang untuk tindakan massal. */
  picked?: Set<number>;
  onPick?: (id: number) => void;
  onPickAll?: () => void;
}) {
  if (leads.length === 0) {
    return <div className="px-4 py-10 text-center text-ink-3">{empty}</div>;
  }
  const pick = picked !== undefined && onPick !== undefined;
  const allPicked = pick && leads.length > 0 && leads.every((l) => picked.has(l.id));
  return (
    <table className={cn("w-full table-fixed border-collapse text-left", pick ? "min-w-[1356px]" : "min-w-[1320px]")}>
      <colgroup>
        {pick && <col className="w-[36px]" />}
        <col className="min-w-[200px]" />
        <col className="w-[110px]" />
        <col className="w-[150px]" />
        <col className="w-[110px]" />
        <col className="w-[240px]" />
        <col className="w-[170px]" />
        <col className="w-[120px]" />
        <col className="w-[150px]" />
        <col className="w-[130px]" />
      </colgroup>
      <thead className="sticky top-0 z-10 bg-paper text-sm text-ink-3">
        <tr className="border-b border-line">
          {pick && (
            <th className="py-1.5 pl-4 font-medium">
              <input
                type="checkbox"
                aria-label="Pilih semua leads yang tampil"
                title="Pilih semua leads yang tampil"
                checked={allPicked}
                ref={(el) => {
                  if (el) el.indeterminate = picked.size > 0 && !allPicked;
                }}
                onChange={() => onPickAll?.()}
              />
            </th>
          )}
          <th className="px-4 py-1.5 font-medium">Nama</th>
          <th className="px-2 py-1.5 font-medium">Label</th>
          <th className="px-2 py-1.5 font-medium">Nomor</th>
          <th className="px-2 py-1.5 font-medium">Status WA</th>
          <th className="px-2 py-1.5 font-medium">Pesan auto kirim</th>
          <th className="px-2 py-1.5 font-medium">Nomor WA kita</th>
          <th className="px-2 py-1.5 font-medium">Status</th>
          <th className="px-2 py-1.5 font-medium">Follow up</th>
          <th className="px-2 py-1.5 font-medium">Terakhir membalas</th>
        </tr>
      </thead>
      <tbody>
        {leads.map((l) => (
          <tr
            key={l.id}
            onClick={() => onSelect(l.id)}
            className={cn(
              "cursor-default border-b border-line/70 hover:bg-black/[0.025]",
              selectedId === l.id && "bg-accent-soft hover:bg-accent-soft",
            )}
          >
            {pick && (
              <td className="py-[7px] pl-4" onClick={(e) => e.stopPropagation()}>
                <input
                  type="checkbox"
                  aria-label={`Pilih ${l.name || l.phone}`}
                  checked={picked.has(l.id)}
                  onChange={() => onPick(l.id)}
                />
              </td>
            )}
            <td className="truncate px-4 py-[7px]">
              <span className="font-medium">{l.name || <span className="text-ink-3">Tanpa nama</span>}</span>
            </td>
            <td className="px-2 py-[7px]">
              <LabelPill label={l.category} />
            </td>
            <td className="tabular truncate px-2 py-[7px] font-mono text-sm text-ink-2">
              {formatPhone(l.phone)}
            </td>
            <td className="truncate px-2 py-[7px] text-sm">
              <WACheckCell lead={l} />
            </td>
            <td className="truncate px-2 py-[7px] text-sm" title={l.draft || undefined}>
              {l.draft ? (
                <>
                  <span className={l.wa_check === "invalid" || l.auto_error ? "text-warn" : "text-accent"}>
                    {l.wa_check === "invalid" || l.auto_error ? "dilewati · " : "● "}
                  </span>
                  <span className="text-ink-2">{l.draft}</span>
                </>
              ) : (
                <span className="text-ink-3">–</span>
              )}
            </td>
            <td className="truncate px-2 py-[7px] text-sm text-ink-2" title={numberLabel(l)}>
              {numberLabel(l) || <span className="text-ink-3">–</span>}
            </td>
            <td className="truncate px-2 py-[7px]">
              <StatusDot status={l.status} />
            </td>
            <td className="truncate px-2 py-[7px]">
              <FollowupCell ymd={l.next_followup} />
            </td>
            <td className="truncate px-2 py-[7px] text-ink-2">{relativeTime(l.last_inbound_at) || <span className="text-ink-3">–</span>}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}
