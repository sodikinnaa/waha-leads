import { Trash2, Upload } from "lucide-react";
import { useCallback, useEffect, useRef, useState } from "react";
import { Button } from "@/components/ui/button";
import { Input, Label, NativeSelect, Textarea } from "@/components/ui/input";
import { Failure, Group, TabBar } from "@/components/forms/parts";
import { api, errorText } from "@/lib/api";
import { useBrand, type Brand } from "@/lib/brand";
import { useGuard } from "@/lib/session";
import { cn } from "@/lib/utils";

type Values = Record<string, string>;
interface Asset {
  id: string;
  kind: string;
  filename: string;
  width: number;
  height: number;
  url: string;
  used_as: string[];
}
interface Reply {
  settings: Values;
  view: Brand;
  assets: Asset[] | null;
  public_base: string;
}
type Tab = "general" | "branding" | "contact" | "public";

const IMAGES: { key: string; kind: string; label: string; hint: string }[] = [
  { key: "logo", kind: "logo", label: "Logo", hint: "Halaman login, menu, dan formulir." },
  { key: "logo_dark", kind: "logo_dark", label: "Logo untuk latar gelap", hint: "Opsional; dipakai formulir saat HP pengisi memakai mode gelap." },
  { key: "favicon", kind: "favicon", label: "Favicon", hint: "Ikon di tab browser. Persegi, minimal 32×32." },
];

/** Nama, logo, warna, dan situs publik; satu sumber untuk semua halaman. */
export function SettingsPage() {
  const guard = useGuard();
  const { asset, reload } = useBrand();
  const [tab, setTab] = useState<Tab>("general");
  const [saved, setSaved] = useState<Reply | null>(null);
  const [edit, setEdit] = useState<Values>({});
  const [view, setView] = useState<Brand | null>(null);
  const [error, setError] = useState("");
  const [done, setDone] = useState("");
  const [busy, setBusy] = useState(false);

  const take = useCallback((r: Reply) => {
    setSaved(r);
    setEdit({});
    setView(r.view);
  }, []);
  useEffect(() => {
    guard(api.Call("GET", "/api/branding") as Promise<Reply>).then(take).catch((e) => setError(errorText(e)));
  }, [guard, take]);

  const changes = Object.fromEntries(Object.entries(edit).filter(([k, v]) => v !== (saved?.settings[k] ?? "")));
  const dirty = Object.keys(changes).length > 0;
  const key = JSON.stringify(changes);
  // Contoh tampilan dihitung server, jadi sama persis dengan hasil setelah disimpan.
  useEffect(() => {
    if (!saved) return;
    if (key === "{}") return setView(saved.view);
    const t = setTimeout(() => {
      guard(api.Call("POST", "/api/branding/preview", { changes: JSON.parse(key) }) as Promise<Reply>)
        .then((r) => {
          setView(r.view);
          setError("");
        })
        .catch((e) => setError(errorText(e)));
    }, 400);
    return () => clearTimeout(t);
  }, [key, saved, guard]);

  if (!saved) return <div className="p-4">{error ? <Failure>{error}</Failure> : <p className="text-ink-3">Memuat…</p>}</div>;
  const val = (k: string) => edit[k] ?? saved.settings[k] ?? "";
  const set = (k: string, v: string) => {
    setDone("");
    setEdit({ ...edit, [k]: v });
  };
  const text = (k: string, label: string, placeholder = "", rows = 0) => (
    <div>
      <Label htmlFor={"b-" + k}>{label}</Label>
      {rows ? <Textarea id={"b-" + k} rows={rows} placeholder={placeholder} value={val(k)} onChange={(e) => set(k, e.target.value)} /> : <Input id={"b-" + k} placeholder={placeholder} value={val(k)} onChange={(e) => set(k, e.target.value)} />}
    </div>
  );
  const color = (k: string, label: string, now: string) => (
    <div>
      <Label htmlFor={"b-" + k}>{label}</Label>
      <div className="flex items-center gap-2">
        <input type="color" aria-label={`Pilih ${label.toLowerCase()}`} className="h-8 w-10 rounded-[5px] border border-line-strong bg-surface p-0.5" value={/^#[0-9a-f]{6}$/i.test(val(k)) ? val(k) : now || "#000000"} onChange={(e) => set(k, e.target.value)} />
        <Input id={"b-" + k} className="w-28 font-mono" placeholder={now || "#rrggbb"} value={val(k)} onChange={(e) => set(k, e.target.value)} />
      </div>
    </div>
  );
  const picture = (key: string, kind: string, label: string, hint: string) => (
    <Picture
      key={key}
      label={label}
      hint={hint}
      kind={kind}
      current={saved.assets?.find((a) => a.id === val(key))}
      onPick={(a) => {
        setSaved({ ...saved, assets: [...(saved.assets ?? []), a] });
        set(key, a.id);
      }}
      onClear={() => set(key, "")}
    />
  );

  return (
    <div className="flex h-full min-w-0 flex-col">
      <header className="flex flex-wrap items-center gap-3 px-4 pt-4 pb-2">
        <h1 className="text-xl font-semibold">Pengaturan umum</h1>
        <span className="ml-auto flex items-center gap-2">
          {done && !dirty && (
            <span role="status" className="text-accent">
              {done}
            </span>
          )}
          {dirty && <Button onClick={() => (setEdit({}), setError(""))}>Batalkan</Button>}
          <Button
            variant="primary"
            disabled={!dirty || busy}
            onClick={async () => {
              setBusy(true);
              setError("");
              try {
                take(await guard(api.Call("PUT", "/api/branding", { changes }) as Promise<Reply>));
                reload();
                setDone("Tersimpan dan langsung berlaku.");
              } catch (e) {
                setError(errorText(e));
              } finally {
                setBusy(false);
              }
            }}
          >
            {busy ? "Menyimpan…" : "Simpan"}
          </Button>
        </span>
      </header>
      <TabBar
        label="Bagian pengaturan"
        value={tab}
        onChange={setTab}
        tabs={[
          { id: "general", label: "Umum" },
          { id: "branding", label: "Branding" },
          { id: "contact", label: "Kontak" },
          { id: "public", label: "Situs publik" },
        ]}
      />
      <div className="min-h-0 flex-1 overflow-y-auto p-4">
        {error && <div className="mb-3"><Failure>{error}</Failure></div>}
        <div className="flex flex-col gap-10 xl:flex-row">
          <div className="max-w-[760px] min-w-0 flex-1">
            {tab === "general" && (
              <>
                <Group title="Nama" note="Dipakai di login, menu, judul tab, dan formulir.">
                  {text("brand_name", "Nama brand", saved.view.brand_name)}
                  {text("app_name", "Nama aplikasi", saved.view.app_name)}
                  {text("tagline", "Tagline")}
                  {text("description", "Deskripsi brand", "", 3)}
                </Group>
                <Group title="Bahasa dan waktu">
                  <div>
                    <Label htmlFor="b-language">Bahasa isi formulir</Label>
                    <NativeSelect id="b-language" className="w-[200px]" value={val("language")} onChange={(e) => set("language", e.target.value)}>
                      <option value="">Bawaan (Indonesia)</option>
                      <option value="id">Indonesia</option>
                      <option value="en">Inggris</option>
                      {val("language") && !["id", "en"].includes(val("language")) && <option value={val("language")}>{val("language")}</option>}
                    </NativeSelect>
                    <p className="mt-1 text-sm text-ink-3">Untuk mesin pencari dan pembaca layar. Tombol dan pesan bawaan tetap berbahasa Indonesia.</p>
                  </div>
                  <div>
                    <Label htmlFor="b-timezone">Zona waktu di file ekspor</Label>
                    <NativeSelect id="b-timezone" className="w-[200px]" value={val("timezone")} onChange={(e) => set("timezone", e.target.value)}>
                      <option value="">Bawaan (WIB)</option>
                      <option value="Asia/Jakarta">WIB (Jakarta)</option>
                      <option value="Asia/Makassar">WITA (Makassar)</option>
                      <option value="Asia/Jayapura">WIT (Jayapura)</option>
                      {val("timezone") && !["Asia/Jakarta", "Asia/Makassar", "Asia/Jayapura"].includes(val("timezone")) && <option value={val("timezone")}>{val("timezone")}</option>}
                    </NativeSelect>
                  </div>
                </Group>
              </>
            )}
            {tab === "branding" && (
              <>
                <Group title="Gambar" note="PNG atau JPG sampai 2 MB. SVG tidak diterima.">
                  {IMAGES.map((i) => picture(i.key, i.kind, i.label, i.hint))}
                </Group>
                <Group title="Warna">
                  <div className="flex flex-wrap gap-6">
                    {color("primary_color", "Warna utama", saved.view.primary)}
                    {color("secondary_color", "Warna kedua", saved.view.secondary)}
                  </div>
                </Group>
                <Group title="Bagian bawah halaman">
                  {text("footer_text", "Teks footer")}
                  {text("copyright_text", "Teks hak cipta")}
                </Group>
              </>
            )}
            {tab === "contact" && (
              <Group title="Bantuan" note="Tampil di bagian bawah formulir.">
                {text("support_email", "Email bantuan", "bantuan@contoh.id")}
                {text("support_whatsapp", "WhatsApp bantuan", "0812…")}
              </Group>
            )}
            {tab === "public" && (
              <>
                <Group title="Alamat dasar" note="Diperiksa dulu: harus benar-benar mengarah ke server ini.">
                  {text("public_base_url", "Alamat publik", saved.public_base)}
                  <p className="text-sm text-ink-3">
                    Link formulir sekarang diawali <span className="font-mono">{saved.public_base}/f/</span>. Domain lama tetap harus mengarah ke server ini supaya link yang sudah dibagikan tidak mati.
                  </p>
                </Group>
                <Group title="Saat link dibagikan" note="Judul dan gambar di WhatsApp atau media sosial.">
                  {text("meta_title", "Judul bawaan")}
                  {text("meta_description", "Deskripsi bawaan", "", 2)}
                  {picture("og_image", "og_image", "Gambar pratinjau link", "Disarankan 1200×630.")}
                </Group>
                <Group title="Halaman hukum" note="Isi alamatnya kalau sudah punya, atau tulis teksnya di sini.">
                  {text("privacy_url", "Alamat kebijakan privasi", "https://…")}
                  {!val("privacy_url") && text("privacy_text", "Teks kebijakan privasi", "Tampil di /kebijakan-privasi", 5)}
                  {text("terms_url", "Alamat ketentuan", "https://…")}
                  {!val("terms_url") && text("terms_text", "Teks ketentuan", "Tampil di /ketentuan", 5)}
                </Group>
              </>
            )}
          </div>
          {view && (tab === "general" || tab === "branding") && <Sample view={view} dirty={dirty} asset={asset} />}
        </div>
      </div>
    </div>
  );
}

function Picture({ label, hint, kind, current, onPick, onClear }: { label: string; hint: string; kind: string; current?: Asset; onPick: (a: Asset) => void; onClear: () => void }) {
  const guard = useGuard();
  const { asset } = useBrand();
  const input = useRef<HTMLInputElement>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  return (
    <div className="flex flex-wrap items-center gap-3">
      <div className="flex h-14 w-32 shrink-0 items-center justify-center overflow-hidden rounded-[5px] border border-line bg-paper">
        {current ? <img src={asset(current.url)} alt={label} className="max-h-full max-w-full object-contain" /> : <span className="text-sm text-ink-3">Belum ada</span>}
      </div>
      <div className="min-w-0 flex-1">
        <div className="font-medium">{label}</div>
        <div className="text-sm text-ink-3">{current ? `${current.width}×${current.height}. ${hint}` : hint}</div>
        <Failure>{error}</Failure>
      </div>
      <input
        ref={input}
        type="file"
        aria-label={`Unggah ${label.toLowerCase()}`}
        accept="image/png,image/jpeg"
        className="hidden"
        onChange={async (e) => {
          const f = e.target.files?.[0];
          e.target.value = "";
          if (!f) return;
          setBusy(true);
          setError("");
          try {
            onPick((await guard(api.Upload("/api/branding/assets", { kind }, f))) as Asset);
          } catch (x) {
            setError(errorText(x));
          } finally {
            setBusy(false);
          }
        }}
      />
      <Button size="sm" disabled={busy} onClick={() => input.current?.click()}>
        <Upload />
        {busy ? "Mengunggah…" : current ? "Ganti" : "Unggah"}
      </Button>
      {current && (
        <Button size="icon" variant="ghost" aria-label={`Hapus ${label.toLowerCase()}`} onClick={onClear}>
          <Trash2 />
        </Button>
      )}
    </div>
  );
}

/** Contoh kecil halaman login dan formulir dengan branding yang sedang diubah. */
function Sample({ view: v, dirty, asset }: { view: Brand; dirty: boolean; asset: (u: string) => string }) {
  const mark = v.logo_url ? <img src={asset(v.logo_url)} alt="" className="max-h-8 max-w-[160px] object-contain" /> : <div className="text-sm font-semibold tracking-[0.08em] uppercase" style={{ color: v.primary }}>{v.brand_name}</div>;
  return (
    <aside aria-label="Contoh tampilan" className="w-full max-w-[320px] shrink-0">
      <h2 className="mb-2 text-sm text-ink-3">{dirty ? "Contoh, belum disimpan" : "Tampilan sekarang"}</h2>
      <div className="overflow-hidden rounded-md border border-line">
        <div className="flex items-center gap-2 border-b border-line bg-paper px-3 py-1.5 text-sm">
          {v.favicon_url ? <img src={asset(v.favicon_url)} alt="" className="size-4" /> : <span className="size-4 rounded-[3px]" style={{ background: v.primary }} />}
          <span className="truncate">{v.brand_name === v.app_name ? v.app_name : `${v.brand_name} | ${v.app_name}`}</span>
        </div>
        <div className="space-y-3 p-4">
          {mark}
          {v.tagline && <p className="text-ink-2">{v.tagline}</p>}
          <div>
            <div className="text-sm font-medium">Nama lengkap</div>
            <div className="mt-1 h-8 rounded-[5px] border border-line-strong" />
          </div>
          <div className={cn("inline-flex h-8 items-center rounded-[5px] px-3 font-medium text-white")} style={{ background: v.primary }}>
            Kirim
          </div>
          {(v.footer_text || v.copyright_text) && (
            <div className="border-t border-line pt-3 text-sm text-ink-3">
              {v.footer_text && <div>{v.footer_text}</div>}
              {v.copyright_text && <div>{v.copyright_text}</div>}
            </div>
          )}
        </div>
      </div>
    </aside>
  );
}
