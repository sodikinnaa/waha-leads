// Link personal: buat, salin, kirim lewat WhatsApp dengan pratinjau, matikan.
import { Ban, Copy, Send } from "lucide-react";
import { useState } from "react";
import { Button } from "@/components/ui/button";
import { NativeSelect, Textarea } from "@/components/ui/input";
import { Failure } from "@/components/forms/parts";
import { accountLabel, useAccounts } from "@/lib/accounts";
import { errorText, type SendPreview } from "@/lib/api";
import { forms, LINK_STATUS, type FormLink } from "@/lib/forms";
import { useGuard } from "@/lib/session";
import { cn, formatDateTime } from "@/lib/utils";

export function CopyButton({ text, label = "Salin" }: { text: string; label?: string }) {
  const [done, setDone] = useState(false);
  return (
    <Button
      size="sm"
      onClick={async () => {
        await navigator.clipboard.writeText(text);
        setDone(true);
        setTimeout(() => setDone(false), 1500);
      }}
    >
      <Copy />
      {done ? "Tersalin" : label}
    </Button>
  );
}

/** Dua langkah seperti kiriman lain: pratinjau dari server, lalu konfirmasi. */
function SendLink({ link, onDone }: { link: FormLink; onDone: () => void }) {
  const guard = useGuard();
  const accounts = useAccounts().filter((a) => a.status === "WORKING");
  const [from, setFrom] = useState("");
  const [text, setText] = useState("Halo Kak {nama}, mohon bantu isi formulir berikut ya:\n{link}");
  const [preview, setPreview] = useState<SendPreview | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const run = async (job: () => Promise<void>) => {
    setBusy(true);
    setError("");
    try {
      await job();
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  };
  return (
    <div className="mt-2 rounded-md border border-line bg-paper p-3">
      {preview ? (
        <>
          <div className="text-sm text-ink-3">
            Dari {accountLabel(accounts, preview.server, preview.session)} ke {link.lead_name}
          </div>
          <p className="selectable mt-2 rounded-md bg-accent-soft px-2.5 py-1.5 break-words whitespace-pre-wrap">{preview.text}</p>
          <p className={cn("mt-2 text-sm", preview.cold ? "text-warn" : "text-ink-3")}>{preview.note.replace(/\s*Tampilkan pratinjau.*$/, "")}</p>
          <div className="mt-2 flex justify-end gap-2">
            <Button size="sm" disabled={busy} onClick={() => setPreview(null)}>
              Ubah
            </Button>
            <Button
              size="sm"
              variant="primary"
              disabled={busy}
              onClick={() =>
                run(async () => {
                  await guard(forms.confirmLink(preview.confirm_code));
                  onDone();
                })
              }
            >
              <Send />
              {busy ? "Mengirim…" : "Kirim sekarang"}
            </Button>
          </div>
        </>
      ) : (
        <>
          <Textarea aria-label="Pesan" rows={3} value={text} onChange={(e) => setText(e.target.value)} />
          <div className="mt-2 flex gap-2">
            <NativeSelect aria-label="Kirim dari nomor" className="min-w-0 flex-1" value={from} onChange={(e) => setFrom(e.target.value)}>
              <option value="">Nomor yang memegang leads</option>
              {accounts.map((a) => (
                <option key={a.server + "/" + a.session} value={a.server + "/" + a.session}>
                  {accountLabel(accounts, a.server, a.session)}
                </option>
              ))}
            </NativeSelect>
            <Button
              size="sm"
              variant="primary"
              disabled={busy || !text.trim()}
              onClick={() =>
                run(async () => {
                  const i = from.indexOf("/");
                  setPreview(await guard(forms.prepareLink(link.id, { server: from.slice(0, Math.max(i, 0)), session: from.slice(i + 1), text })));
                })
              }
            >
              {busy ? "Memeriksa…" : "Lihat pratinjau"}
            </Button>
          </div>
        </>
      )}
      <Failure>{error}</Failure>
    </div>
  );
}

export function LinkRow({ link: l, title, onChanged }: { link: FormLink; title: string; onChanged: () => void }) {
  const guard = useGuard();
  const [sending, setSending] = useState(false);
  const [error, setError] = useState("");
  const live = !["expired", "revoked"].includes(l.status);
  const times = [
    ["dibuat", l.created_at],
    ["terkirim", l.sent_at],
    ["dibuka", l.opened_at],
    ["diisi", l.submitted_at],
    [l.status === "expired" ? "kedaluwarsa" : "berlaku sampai", l.expires_at],
  ].filter(([, t]) => t) as [string, number][];
  return (
    <li className="py-3">
      <div className="flex flex-wrap items-center gap-2">
        <span className="min-w-0 flex-1">
          <span className="font-medium">{title}</span>
          <span className={cn("ml-2 text-sm", live ? "text-ink-2" : "text-ink-3")}>{LINK_STATUS[l.status]}</span>
          <span className="block text-sm text-ink-3">{times.map(([k, t]) => `${k} ${formatDateTime(t)}`).join(" · ")}</span>
        </span>
        {live && (
          <>
            {l.url && <CopyButton text={l.url} label="Salin link" />}
            {l.status !== "submitted" && (
              <Button size="sm" onClick={() => setSending(!sending)}>
                <Send />
                Kirim…
              </Button>
            )}
            <Button size="icon" variant="ghost" aria-label="Matikan link" title="Matikan link" onClick={() => confirm("Matikan link ini? Link tidak bisa dibuka lagi.") && guard(forms.revoke(l.id)).then(onChanged).catch((e) => setError(errorText(e)))}>
              <Ban />
            </Button>
          </>
        )}
      </div>
      {sending && live && (
        <SendLink
          link={l}
          onDone={() => {
            setSending(false);
            onChanged();
          }}
        />
      )}
      <Failure>{error}</Failure>
    </li>
  );
}

export function ExpirySelect({ value, onChange }: { value: number; onChange: (n: number) => void }) {
  return (
    <NativeSelect aria-label="Masa berlaku" className="w-auto" value={value} onChange={(e) => onChange(Number(e.target.value))}>
      {[7, 14, 30, 90].map((d) => (
        <option key={d} value={d}>
          Berlaku {d} hari
        </option>
      ))}
    </NativeSelect>
  );
}
