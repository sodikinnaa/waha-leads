// Hapus semua leads yang cocok dengan filter halaman Leads: jumlah dan ID-nya
// ditunjukkan dulu, lalu persis itu yang dihapus setelah disetujui.

import { Trash2 } from "lucide-react";
import { useState } from "react";
import { DeleteDialog } from "@/components/delete-dialog";
import { Button } from "@/components/ui/button";
import { Dialog, DialogClose, DialogContent } from "@/components/ui/dialog";
import { api, type LeadDeleteFilter, type LeadDeleteResult } from "@/lib/api";
import { useGuard } from "@/lib/session";

const KEPT: Record<string, string> = {
  nomor_valid: "nomornya valid",
  ada_percakapan: "sudah ada percakapan",
  stop: "ada di daftar STOP",
  nomor_belum_dicek: "nomornya belum dicek",
};

export function DeleteByFilter({ filter, summary, disabled, onDone }: { filter: LeadDeleteFilter; summary: string; disabled: boolean; onDone: (r: LeadDeleteResult) => void }) {
  const guard = useGuard();
  const [plan, setPlan] = useState<{ filter: LeadDeleteFilter; summary: string; res: LeadDeleteResult } | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function preview() {
    setBusy(true);
    setError("");
    try {
      setPlan({ filter, summary, res: await guard(api.DeleteLeadsByFilter(filter, "")) });
    } catch (e) {
      setError(String(e));
    } finally {
      setBusy(false);
    }
  }

  const res = plan?.res;
  const kept = Object.entries(res?.dilindungi ?? {});
  const body = res && (
    <>
      {plan.summary && <span className="block">Filter: {plan.summary}.</span>}
      {res.jumlah > 0 && <span className="mt-1 block">Data leads, catatan, dan jadwalnya dihapus permanen dan tidak bisa dikembalikan.</span>}
      {kept.length > 0 && (
        <span className="mt-1 block">Tidak ikut dihapus: {kept.map(([k, n]) => `${n} ${KEPT[k] ?? k}`).join(", ")}.</span>
      )}
      {!!res.sisa && <span className="mt-1 block">Masih ada {res.sisa} lagi di luar batas sekali hapus. Ulangi setelah ini.</span>}
      {res.jumlah > 0 && (
        <span className="mt-2 block">
          ID leads:
          <span className="tabular mt-1 block max-h-40 overflow-y-auto rounded-md bg-paper px-3 py-2 text-ink" data-delete-ids>
            {res.lead_ids.join(", ")}
          </span>
        </span>
      )}
    </>
  );

  return (
    <>
      <Button size="sm" variant="danger-outline" disabled={disabled || busy} onClick={() => void preview()} title={disabled ? "Pilih minimal satu filter dulu, misalnya WA tidak valid." : "Jumlah dan ID-nya ditunjukkan dulu sebelum dihapus."}>
        <Trash2 />
        {busy ? "Menghitung…" : "Hapus sesuai filter"}
      </Button>
      {res && res.jumlah > 0 ? (
        <DeleteDialog
          open
          title={`Hapus ${res.jumlah} leads?`}
          description={body}
          confirmLabel={`Hapus ${res.jumlah} leads`}
          onClose={() => setPlan(null)}
          onConfirm={async () => onDone(await guard(api.DeleteLeadsByFilter(plan!.filter, res.confirm_code!)))}
        />
      ) : (
        <Dialog
          open={!!res || !!error}
          onOpenChange={(o) => {
            if (o) return;
            setPlan(null);
            setError("");
          }}
        >
          <DialogContent title={error ? "Tidak bisa dihapus" : "Tidak ada yang bisa dihapus"} description={error || body}>
            <div className="flex justify-end">
              <DialogClose asChild>
                <Button>Tutup</Button>
              </DialogClose>
            </div>
          </DialogContent>
        </Dialog>
      )}
    </>
  );
}
