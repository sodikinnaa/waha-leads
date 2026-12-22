import { Send } from "lucide-react";
import { useEffect, useState } from "react";
import { api, type Account, type Lead, type SendPreview } from "@/lib/api";
import { accountLabel } from "@/lib/accounts";
import { useGuard } from "@/lib/session";
import { formatPhone } from "@/lib/utils";
import { Button } from "./ui/button";
import { Label, NativeSelect, Textarea } from "./ui/input";

const key = (server: string, session: string) => (session ? `${server}/${session}` : "");

/**
 * Kirim WhatsApp ke leads langsung dari dashboard. Dua langkah seperti di MCP:
 * pratinjau (cek nomor + jeda kontak dingin), lalu kirim setelah dikonfirmasi.
 */
export function SendBox({ lead, accounts, onSent }: { lead: Lead; accounts: Account[]; onSent: () => void }) {
  const guard = useGuard();
  const working = accounts.filter((a) => a.status === "WORKING");
  const holder = key(lead.wa_server, lead.wa_session);
  const [from, setFrom] = useState(holder || (working[0] ? key(working[0].server, working[0].session) : ""));
  const [text, setText] = useState("");
  const [preview, setPreview] = useState<SendPreview | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [done, setDone] = useState("");

  // Leads lain dipilih: mulai dari awal dengan nomor pemegangnya.
  useEffect(() => {
    setFrom(holder || (working[0] ? key(working[0].server, working[0].session) : ""));
    setText("");
    setPreview(null);
    setError("");
    setDone("");
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [lead.id]);

  const fromLabel = (k: string) => {
    const i = k.indexOf("/");
    return i < 0 ? k : accountLabel(accounts, k.slice(0, i), k.slice(i + 1)) || k.slice(i + 1);
  };

  async function prepare() {
    setBusy(true);
    setError("");
    setDone("");
    try {
      const i = from.indexOf("/");
      setPreview(await guard(api.PrepareMessage(lead.phone, text, i < 0 ? "" : from.slice(0, i), i < 0 ? "" : from.slice(i + 1))));
    } catch (e) {
      setError(String(e));
    } finally {
      setBusy(false);
    }
  }

  async function confirm() {
    if (!preview) return;
    setBusy(true);
    setError("");
    try {
      const r = await guard(api.ConfirmMessage(preview.confirm_code));
      setDone(`Terkirim dari ${fromLabel(key(r.server, r.session))}.` + (r.warning ? ` (${r.warning})` : ""));
      setText("");
      setPreview(null);
      // Pesan masuk riwayat lewat webhook WAHA; beri jeda sebentar sebelum muat ulang.
      setTimeout(onSent, 2500);
    } catch (e) {
      setError(String(e));
      setPreview(null);
    } finally {
      setBusy(false);
    }
  }

  const holderMissing = holder && !accounts.some((a) => key(a.server, a.session) === holder);

  return (
    <div className="border-b border-line px-4 py-3">
      <Label htmlFor="send-text">Kirim WhatsApp</Label>
      {!preview ? (
        <>
          <Textarea
            id="send-text"
            rows={3}
            placeholder={`Pesan untuk ${lead.name || formatPhone(lead.phone)}`}
            value={text}
            disabled={busy}
            onChange={(e) => setText(e.target.value)}
          />
          <div className="mt-1.5 flex items-center gap-2">
            <NativeSelect aria-label="Kirim dari nomor" className="min-w-0 flex-1" value={from} disabled={busy} onChange={(e) => setFrom(e.target.value)}>
              {!from && <option value="">Pilih nomor pengirim</option>}
              {holderMissing && <option value={holder}>{lead.wa_session} (tidak aktif)</option>}
              {working.map((a) => (
                <option key={key(a.server, a.session)} value={key(a.server, a.session)}>
                  Dari {accountLabel(accounts, a.server, a.session)}
                  {key(a.server, a.session) === holder ? " · pemegang" : ""}
                </option>
              ))}
            </NativeSelect>
            <Button size="sm" variant="primary" disabled={busy || !text.trim() || !from} onClick={prepare}>
              <Send />
              {busy ? "Memeriksa…" : "Kirim…"}
            </Button>
          </div>
        </>
      ) : (
        <div className="rounded-md border border-line bg-paper p-3">
          <div className="text-sm text-ink-3">
            Dari <span className="font-medium text-ink">{fromLabel(key(preview.server, preview.session))}</span> ke{" "}
            <span className="tabular font-mono text-ink">{formatPhone(lead.phone)}</span>
          </div>
          <p className="selectable mt-2 rounded-md bg-accent-soft px-2.5 py-1.5 whitespace-pre-wrap">{preview.text}</p>
          <p className={"mt-2 text-sm " + (preview.cold ? "text-warn" : "text-ink-3")}>
            {preview.note.replace(/\s*Tampilkan pratinjau.*$/, "")}
          </p>
          <div className="mt-2 flex justify-end gap-2">
            <Button size="sm" disabled={busy} onClick={() => setPreview(null)}>
              Ubah
            </Button>
            <Button size="sm" variant="primary" disabled={busy} onClick={confirm}>
              <Send />
              {busy ? "Mengirim…" : "Kirim sekarang"}
            </Button>
          </div>
        </div>
      )}
      {error && <p className="mt-2 text-sm text-danger">{error}</p>}
      {done && <p className="mt-2 text-sm text-accent">{done}</p>}
    </div>
  );
}
