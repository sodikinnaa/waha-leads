import { statusLabel, type Status } from "@/lib/api";
import { cn } from "@/lib/utils";

const dot: Record<Status, string> = {
  belum_dichat: "bg-st-belum",
  sudah_dichat: "bg-st-sudah",
  membalas: "bg-st-membalas",
  minat: "bg-st-minat",
  tidak_minat: "bg-st-tidak",
  deal: "bg-st-deal",
};

/** Status leads: titik warna + teks. Sengaja bukan pil warna-warni. */
export function StatusDot({ status, className }: { status: Status; className?: string }) {
  return (
    <span className={cn("inline-flex items-center gap-1.5", className)}>
      <span className={cn("size-[7px] shrink-0 rounded-full", dot[status])} />
      <span>{statusLabel(status)}</span>
    </span>
  );
}

const sessionStyle: Record<string, [string, string]> = {
  WORKING: ["Aktif", "text-st-minat"],
  SCAN_QR_CODE: ["Perlu scan QR", "text-warn"],
  STARTING: ["Menyala…", "text-ink-3"],
  STOPPED: ["Mati", "text-ink-3"],
  FAILED: ["Gagal", "text-danger"],
};

export function SessionStatus({ status }: { status: string }) {
  const [label, color] = sessionStyle[status] ?? [status, "text-ink-2"];
  return <span className={cn("font-medium", color)}>{label}</span>;
}
