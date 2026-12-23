import { MessagesSquare } from "lucide-react";
import { Button } from "@/components/ui/button";

export function EmptyRoom({ count }: { count: number }) {
  return (
    <div className="flex h-full flex-col items-center justify-center gap-3 border-b-[6px] border-accent bg-paper px-10 text-center">
      <MessagesSquare className="size-14 text-line-strong" strokeWidth={1.25} />
      <div className="text-xl font-light text-ink">Chat WhatsApp</div>
      <p className="max-w-[420px] text-ink-2">
        Pilih chat di sebelah kiri untuk membaca dan membalas. Menampilkan {count} nomor WA yang webhook-nya terpasang ke sistem
        ini.
      </p>
    </div>
  );
}

export function NoAccounts({ error, onGoAccounts }: { error: string; onGoAccounts: () => void }) {
  return (
    <div className="flex h-full flex-col items-center justify-center gap-3 bg-paper p-10 text-center">
      <MessagesSquare className="size-12 text-line-strong" strokeWidth={1.25} />
      <div className="text-lg font-semibold">Belum ada nomor yang tampil di Chat</div>
      <p className="max-w-[440px] text-ink-2">
        Halaman ini hanya menampilkan nomor WA yang webhook-nya terpasang ke sistem ini. Pasang webhook di halaman Nomor
        WhatsApp.
      </p>
      {error && <p className="text-danger">{error}</p>}
      <Button onClick={onGoAccounts}>Buka Nomor WhatsApp</Button>
    </div>
  );
}
