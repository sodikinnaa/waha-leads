import { useEffect, useState } from "react";
import { api, queueable, renderTemplate, type Lead, type Template } from "@/lib/api";
import { useGuard } from "@/lib/session";
import { Button } from "./ui/button";
import { Label, NativeSelect, Textarea } from "./ui/input";

/** Pesan auto kirim untuk satu calon leads: pilih template atau tulis sendiri. */
export function DraftBox({ lead, onSaved }: { lead: Lead; onSaved: (l: Lead) => void }) {
  const guard = useGuard();
  const [templates, setTemplates] = useState<Template[]>([]);
  const [text, setText] = useState(lead.draft ?? "");
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState("");

  useEffect(() => {
    guard(api.Templates())
      .then((l) => setTemplates(l ?? []))
      .catch(() => {});
  }, [guard]);
  useEffect(() => {
    setText(lead.draft ?? "");
    setMsg("");
  }, [lead.id, lead.draft]);

  if (!queueable(lead) && !lead.draft) return null;

  async function save(draft: string) {
    setBusy(true);
    setMsg("");
    try {
      onSaved(await guard(api.UpdateLead(lead.id, { draft })));
      setMsg(draft ? "Masuk antrian auto kirim." : "Dikeluarkan dari antrian.");
    } catch (e) {
      setMsg(String(e));
    } finally {
      setBusy(false);
    }
  }

  const blocked = lead.wa_check === "invalid" ? "Nomor tidak terdaftar di WhatsApp, jadi dilewati auto kirim." : lead.auto_error;

  return (
    <div className="border-b border-line px-4 py-3">
      <div className="flex items-center gap-2">
        <Label htmlFor="draft" className="mb-0">
          Pesan auto kirim
        </Label>
        <span className={"ml-auto text-sm " + (lead.draft && !blocked ? "text-accent" : "text-ink-3")}>
          {lead.draft ? (blocked ? "Dilewati" : "Di antrian") : "Belum diisi"}
        </span>
      </div>
      {templates.length > 0 && (
        <NativeSelect
          aria-label="Isi dari template"
          className="mt-1.5"
          value=""
          disabled={busy}
          onChange={(e) => {
            const t = templates.find((x) => x.id === Number(e.target.value));
            if (t) setText(renderTemplate(t.body, lead));
          }}
        >
          <option value="">Isi dari template…</option>
          {templates.map((t) => (
            <option key={t.id} value={t.id}>
              {t.name}
            </option>
          ))}
        </NativeSelect>
      )}
      <Textarea
        id="draft"
        className="mt-1.5"
        rows={3}
        placeholder="Pesan pertama yang dikirim otomatis oleh rotator"
        value={text}
        disabled={busy}
        onChange={(e) => setText(e.target.value)}
      />
      {blocked && <p className="mt-1 text-sm text-warn">{blocked}</p>}
      <div className="mt-1.5 flex items-center justify-end gap-2">
        {msg && <span className="mr-auto text-sm text-ink-2">{msg}</span>}
        {lead.draft && (
          <Button size="sm" variant="ghost" disabled={busy} onClick={() => save("")}>
            Keluarkan
          </Button>
        )}
        <Button size="sm" disabled={busy || !text.trim() || (text.trim() === (lead.draft ?? "") && !lead.auto_error)} onClick={() => save(text.trim())}>
          Simpan pesan
        </Button>
      </div>
    </div>
  );
}
