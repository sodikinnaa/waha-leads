// Pengaturan formulir: berlaku langsung, tanpa menerbitkan ulang.
import { Input, Label, NativeSelect, Textarea } from "@/components/ui/input";
import { Check, Group } from "@/components/forms/parts";
import type { Contact, Definition, FormSettings } from "@/lib/forms";

const CONTACTS: { id: Contact; label: string; hint: string }[] = [
  { id: "anonymous", label: "Anonim", hint: "Tidak meminta identitas dan tidak pernah dihubungkan ke leads." },
  { id: "optional", label: "Identitas boleh diisi", hint: "Nomor WhatsApp tidak wajib." },
  { id: "required", label: "Identitas wajib", hint: "Butuh pertanyaan nomor WhatsApp yang wajib dan disimpan ke data leads." },
];

/** Isian datetime-local memakai jam komputer; server menyimpan unix detik. */
const toLocal = (t: number) => (t ? new Date(t * 1000 - new Date(t * 1000).getTimezoneOffset() * 60_000).toISOString().slice(0, 16) : "");
const toUnix = (v: string) => (v ? Math.floor(new Date(v).getTime() / 1000) : 0);
const count = (v: string) => Math.max(0, Math.floor(Number(v) || 0));

export function FormSettingsTab({
  settings: s,
  def,
  slug,
  base,
  readOnly,
  onSettings,
  onDef,
  onSlug,
}: {
  settings: FormSettings;
  def: Definition;
  slug: string;
  base: string;
  readOnly: boolean;
  onSettings: (s: FormSettings) => void;
  onDef: (d: Definition) => void;
  onSlug: (slug: string) => void;
}) {
  const set = (p: Partial<FormSettings>) => onSettings({ ...s, ...p });
  const text = (k: "category" | "product" | "campaign", label: string, placeholder: string) => (
    <div>
      <Label htmlFor={"fs-" + k}>{label}</Label>
      <Input id={"fs-" + k} placeholder={placeholder} value={s[k]} onChange={(e) => set({ [k]: e.target.value })} />
    </div>
  );
  return (
    <fieldset disabled={readOnly} className="mx-auto max-w-[820px] min-w-0">
      <Group title="Alamat dan pengelompokan" note="Alamat lama tetap diteruskan ke yang baru.">
        <div>
          <Label htmlFor="fs-slug">Alamat formulir</Label>
          <div className="flex min-w-0 items-center gap-1">
            <span className="min-w-0 truncate text-ink-3">{base}/f/</span>
            <Input id="fs-slug" className="min-w-[160px] flex-1" value={slug} onChange={(e) => onSlug(e.target.value.toLowerCase().replace(/[^a-z0-9-]/g, "-"))} />
          </div>
        </div>
        <div className="grid gap-3 sm:grid-cols-3">
          {text("category", "Kategori", "mis. Pendaftaran")}
          {text("product", "Produk", "mis. Paket Dasar")}
          {text("campaign", "Campaign", "opsional")}
        </div>
      </Group>
      <Group title="Penerimaan jawaban">
        <Check checked={s.accept_responses} onChange={(v) => set({ accept_responses: v })}>
          Terima jawaban
        </Check>
        <div className="grid gap-3 sm:grid-cols-2">
          <div>
            <Label htmlFor="fs-start">Dibuka mulai</Label>
            <Input id="fs-start" type="datetime-local" value={toLocal(s.start_at)} onChange={(e) => set({ start_at: toUnix(e.target.value) })} />
          </div>
          <div>
            <Label htmlFor="fs-end">Ditutup pada</Label>
            <Input id="fs-end" type="datetime-local" value={toLocal(s.end_at)} onChange={(e) => set({ end_at: toUnix(e.target.value) })} />
          </div>
          <div>
            <Label htmlFor="fs-max">Batas jumlah jawaban</Label>
            <Input id="fs-max" inputMode="numeric" placeholder="Tanpa batas" value={s.max_responses || ""} onChange={(e) => set({ max_responses: count(e.target.value) })} />
          </div>
        </div>
        <Check checked={s.allow_multiple} onChange={(v) => set({ allow_multiple: v })}>
          Satu orang boleh mengisi lebih dari sekali
        </Check>
        <Check checked={s.allow_edit} onChange={(v) => set({ allow_edit: v })} hint="Pengisi mendapat link untuk mengubah jawabannya.">
          Jawaban boleh diubah setelah dikirim
        </Check>
        <Check checked={s.spam_protection} onChange={(v) => set({ spam_protection: v })}>
          Saring kiriman robot
        </Check>
      </Group>
      <Group title="Identitas pengisi">
        {CONTACTS.map((c) => (
          <label key={c.id} className="flex items-start gap-2">
            <input type="radio" name="contact" className="mt-[3px] accent-accent" checked={s.contact === c.id} onChange={() => set({ contact: c.id })} />
            <span>
              {c.label}
              <span className="block text-sm text-ink-3">{c.hint}</span>
            </span>
          </label>
        ))}
      </Group>
      <Group title="Tampilan" note="Ikut versi: baru terlihat setelah diterbitkan.">
        <Check checked={!!def.show_progress} onChange={(v) => onDef({ ...def, show_progress: v })}>
          Tampilkan kemajuan pengisian
        </Check>
        <Check checked={!!def.show_section_number} onChange={(v) => onDef({ ...def, show_section_number: v })}>
          Tampilkan nomor bagian
        </Check>
        <div>
          <Label htmlFor="fs-thanks">Pesan setelah mengisi</Label>
          <Textarea id="fs-thanks" rows={2} placeholder="Terima kasih, jawaban Anda sudah kami terima." value={def.success_message ?? ""} onChange={(e) => onDef({ ...def, success_message: e.target.value })} />
        </div>
        <div>
          <Label htmlFor="fs-redirect">Lanjutkan ke alamat ini setelah mengisi</Label>
          <Input id="fs-redirect" placeholder="https://… (opsional)" value={s.redirect_url} onChange={(e) => set({ redirect_url: e.target.value })} />
        </div>
      </Group>
      <Group title="Setelah jawaban masuk">
        <Check checked={s.notify} onChange={(v) => set({ notify: v })} hint="Muncul sebagai angka di menu Formulir.">
          Tandai jawaban baru perlu perhatian
        </Check>
        <Check checked={s.ai.enabled} onChange={(v) => set({ ai: { ...s.ai, enabled: v } })} hint="Memakai penyedia AI utama. Nomor, email, alamat, dan file tidak ikut dikirim ke AI.">
          Analisis setiap jawaban dengan AI
        </Check>
        <div>
          <Label htmlFor="fs-ai">Petunjuk untuk analisis AI</Label>
          <Textarea id="fs-ai" rows={3} placeholder="mis. Ringkas kebutuhan pengisi dan nilai seberapa mendesak." value={s.ai.instructions} onChange={(e) => set({ ai: { ...s.ai, instructions: e.target.value } })} />
        </div>
        <div>
          <Label htmlFor="fs-keep">Hapus jawaban setelah</Label>
          <NativeSelect id="fs-keep" className="w-[200px]" value={s.retention_days} onChange={(e) => set({ retention_days: Number(e.target.value) })}>
            {[...new Set([0, 30, 90, 180, 365, 730, s.retention_days])].map((d) => (
              <option key={d} value={d}>
                {d ? `${d} hari` : "Disimpan terus"}
              </option>
            ))}
          </NativeSelect>
          {s.retention_days > 0 && <p className="mt-1 text-sm text-warn">Jawaban yang lebih lama dari {s.retention_days} hari dihapus permanen.</p>}
        </div>
      </Group>
    </fieldset>
  );
}
