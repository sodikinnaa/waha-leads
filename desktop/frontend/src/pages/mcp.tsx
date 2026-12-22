import { Check, Copy, Eye, EyeOff } from "lucide-react";
import { useEffect, useState } from "react";
import { Button } from "@/components/ui/button";
import { api, type McpEndpoint } from "@/lib/api";
import { useGuard } from "@/lib/session";

const INFO: Record<McpEndpoint["kind"], { title: string; desc: string; name: string }> = {
  daily: {
    title: "MCP harian",
    desc: "Untuk dipakai sehari-hari: baca chat, cari yang belum dibalas, kirim pesan (dua langkah), impor dan ubah leads, follow up.",
    name: "waha-leads",
  },
  admin: {
    title: "MCP admin",
    desc: "Tool harian ditambah kelola nomor: buat sesi baru + QR, restart, dan stop. Pakai hanya saat perlu.",
    name: "waha-leads-admin",
  },
};

function CopyButton({ text, label }: { text: string; label: string }) {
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
      {done ? <Check /> : <Copy />}
      {done ? "Tersalin" : label}
    </Button>
  );
}

function Field({ label, value, shown, copyLabel }: { label: string; value: string; shown: string; copyLabel: string }) {
  return (
    <div>
      <div className="mb-1 text-sm text-ink-3">{label}</div>
      <div className="flex items-center gap-2">
        <code className="min-w-0 flex-1 truncate rounded-[5px] border border-line bg-paper px-2 py-1.5 font-mono text-sm">{shown}</code>
        <CopyButton text={value} label={copyLabel} />
      </div>
    </div>
  );
}

function EndpointCard({ ep }: { ep: McpEndpoint }) {
  const [reveal, setReveal] = useState(false);
  const info = INFO[ep.kind];
  const masked = ep.token ? ep.token.slice(0, 6) + "•".repeat(20) + ep.token.slice(-4) : "(kosong)";
  const command = `claude mcp add --transport http ${info.name} ${ep.url} \\\n  --header "Authorization: Bearer ${ep.token}"`;
  const commandShown = reveal ? command : command.replace(ep.token, masked);

  return (
    <section className="rounded-[7px] border border-line bg-surface p-4">
      <div className="mb-3 flex items-start gap-3">
        <div className="min-w-0 flex-1">
          <h2 className="font-semibold">{info.title}</h2>
          <p className="text-ink-2">{info.desc}</p>
        </div>
        <Button variant="ghost" size="sm" onClick={() => setReveal((v) => !v)}>
          {reveal ? <EyeOff /> : <Eye />}
          {reveal ? "Sembunyikan" : "Tampilkan token"}
        </Button>
      </div>
      <div className="space-y-3">
        <Field label="URL" value={ep.url} shown={ep.url} copyLabel="Salin URL" />
        <Field label="Token (header Authorization: Bearer …)" value={ep.token} shown={reveal ? ep.token : masked} copyLabel="Salin token" />
        {ep.connector_url && (
          <Field
            label="URL connector claude.ai (Settings → Connectors → tambah custom connector; token sudah di dalam URL, jangan dibagikan)"
            value={ep.connector_url}
            shown={reveal ? ep.connector_url : ep.connector_url.replace(ep.token, masked)}
            copyLabel="Salin URL connector"
          />
        )}
        <div>
          <div className="mb-1 text-sm text-ink-3">Perintah Claude Code</div>
          <div className="flex items-start gap-2">
            <pre className="min-w-0 flex-1 overflow-x-auto rounded-[5px] border border-line bg-paper px-2 py-1.5 font-mono text-sm whitespace-pre">
              {commandShown}
            </pre>
            <CopyButton text={command} label="Salin perintah" />
          </div>
        </div>
      </div>
    </section>
  );
}

export function McpPage() {
  const guard = useGuard();
  const [endpoints, setEndpoints] = useState<McpEndpoint[] | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    guard(api.McpInfo())
      .then((r) => setEndpoints(r?.endpoints ?? []))
      .catch((e) => setError(String(e)));
  }, [guard]);

  return (
    <div className="flex h-full min-w-0 flex-col">
      <header className="flex items-center gap-3 border-b border-line px-4 pt-4 pb-3">
        <h1 className="text-xl font-semibold">Akses MCP</h1>
        <span className="text-ink-3">sambungkan Claude ke data leads</span>
      </header>
      <div className="min-h-0 flex-1 overflow-y-auto p-4">
        <div className="max-w-[760px] space-y-4">
          <p className="rounded-md bg-warn-soft px-3 py-2 text-warn">
            Token ini seperti password: siapa pun yang memegangnya bisa membaca chat dan mengirim WhatsApp lewat nomor kamu. Jangan dibagikan.
            Untuk menggantinya, ubah <code className="font-mono">MCP_TOKEN</code> / <code className="font-mono">MCP_ADMIN_TOKEN</code> di
            <code className="font-mono"> /opt/waha-leads/.env</code> di server lalu restart service.
          </p>
          {error && <p className="text-danger">{error}</p>}
          {!endpoints && !error && <p className="text-ink-3">Memuat…</p>}
          {endpoints?.map((ep) => <EndpointCard key={ep.kind} ep={ep} />)}
        </div>
      </div>
    </div>
  );
}
