import { useCallback, useEffect, useState } from "react";
import { NativeSelect } from "@/components/ui/input";
import { api, type LabelCount } from "./api";
import { useGuard } from "./session";
import { cn } from "./utils";

/** Daftar label leads (kategori usaha) dan jumlahnya; reload() setelah ada perubahan. */
export function useLabels() {
  const guard = useGuard();
  const [labels, setLabels] = useState<LabelCount[]>([]);
  const reload = useCallback(() => {
    guard(api.Labels())
      .then((l) => setLabels(l ?? []))
      .catch(() => {});
  }, [guard]);
  useEffect(reload, [reload]);
  return { labels, reload };
}

/** Pilihan filter label: "" semua, "-" belum berlabel. */
export function LabelFilterSelect({
  labels,
  value,
  onChange,
  className,
  allLabel = "Semua label",
}: {
  labels: LabelCount[];
  value: string;
  onChange: (v: string) => void;
  className?: string;
  allLabel?: string;
}) {
  const named = labels.filter((l) => l.label);
  const none = labels.find((l) => !l.label);
  return (
    <NativeSelect aria-label="Filter label" className={className} value={value} onChange={(e) => onChange(e.target.value)}>
      <option value="">{allLabel}</option>
      {named.map((l) => (
        <option key={l.label} value={l.label}>
          {l.label} ({l.total})
        </option>
      ))}
      {none && <option value="-">Belum berlabel ({none.total})</option>}
    </NativeSelect>
  );
}

/** Label sebagai pil kecil; warnanya tetap untuk label yang sama. */
const COLORS = ["bg-[#e6efe9] text-[#24543a]", "bg-[#ece8f5] text-[#4b3a7a]", "bg-[#f6ebdc] text-[#7a4b12]", "bg-[#e3edf5] text-[#20496e]", "bg-[#f5e4e4] text-[#7a2d2d]", "bg-[#eeeee4] text-[#4f4f22]"];
export function LabelPill({ label }: { label: string }) {
  if (!label) return <span className="text-ink-3">–</span>;
  let h = 0;
  for (const c of label.toLowerCase()) h = (h * 31 + c.charCodeAt(0)) >>> 0;
  return <span className={cn("inline-block max-w-full truncate rounded-[4px] px-1.5 text-sm", COLORS[h % COLORS.length])}>{label}</span>;
}
