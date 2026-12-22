// Halaman Chat ala WhatsApp Web: daftar chat di kiri, isi percakapan di
// kanan, panel leads bisa dibuka di sisi kanan. Pembagian komponennya
// mengikuti tata letak yuvraj24/WhatsApp-Clone (MIT): header daftar, kotak
// cari, item chat, header ruang chat, gelembung kiri/kanan, kotak ketik.
// Hanya nomor yang webhook sistem ini terpasang yang tampil.

import {
  Bookmark,
  Check,
  Image,
  MessagesSquare,
  PanelRightClose,
  PanelRightOpen,
  Paperclip,
  RefreshCw,
  Search,
  SendHorizontal,
  X,
} from "lucide-react";
import { useCallback, useEffect, useMemo, useRef, useState, type DragEvent, type KeyboardEvent } from "react";
import { AttachmentView } from "@/components/attachment";
import { SavedFilePicker } from "@/components/saved-files";
import { SendFileDialog } from "@/components/send-file";
import { LeadPanel } from "@/components/lead-panel";
import { StatusDot } from "@/components/status";
import { Button } from "@/components/ui/button";
import { NativeSelect } from "@/components/ui/input";
import {
  api,
  errorText,
  FILE_TYPES,
  MAX_FILE_SIZE,
  type Account,
  type InboxChat,
  type InboxMessage,
  type Lead,
  type SavedFile,
  type SendPreview,
  type SendResult,
} from "@/lib/api";
import { accountLabel } from "@/lib/accounts";
import { useGuard } from "@/lib/session";
import { cn, formatPhone } from "@/lib/utils";

const CHATS_EVERY = 30_000;
const ROOM_EVERY = 10_000;

type Tab = "all" | "unreplied" | "leads" | "others";
const TABS: { id: Tab; label: string }[] = [
  { id: "all", label: "Semua" },
  { id: "unreplied", label: "Belum dibalas" },
  { id: "leads", label: "Leads" },
  { id: "others", label: "Bukan leads" },
];

const chatKey = (c: { server: string; session: string; chat_id: string }) => `${c.server}/${c.session}/${c.chat_id}`;
const accKey = (a: { server: string; session: string }) => `${a.server}/${a.session}`;

export function displayName(c: Pick<InboxChat, "lead_name" | "name" | "phone">) {
  return c.lead_name || c.name || formatPhone(c.phone) || "Nomor tersembunyi";
}

// ---- Waktu (WIB) ----

const WIB = "Asia/Jakarta";
const dayOf = (unix: number) => new Intl.DateTimeFormat("en-CA", { timeZone: WIB }).format(new Date(unix * 1000));
const clock = (unix: number) =>
  new Date(unix * 1000).toLocaleTimeString("id-ID", {
    timeZone: WIB,
    hour: "2-digit",
    minute: "2-digit",
  });

function daysAgo(unix: number) {
  const a = new Date(dayOf(unix) + "T00:00:00Z").getTime();
  const b = new Date(dayOf(Date.now() / 1000) + "T00:00:00Z").getTime();
  return Math.round((b - a) / 86_400_000);
}

/** Waktu di daftar chat: jam (hari ini), "Kemarin", nama hari, atau tanggal. */
function listTime(unix: number) {
  if (!unix) return "";
  const d = daysAgo(unix);
  if (d <= 0) return clock(unix);
  if (d === 1) return "Kemarin";
  if (d < 7)
    return new Date(unix * 1000).toLocaleDateString("id-ID", {
      timeZone: WIB,
      weekday: "long",
    });
  return new Date(unix * 1000).toLocaleDateString("id-ID", {
    timeZone: WIB,
    day: "2-digit",
    month: "2-digit",
    year: "2-digit",
  });
}

/** Pemisah tanggal di ruang chat. */
function dayLabel(unix: number) {
  const d = daysAgo(unix);
  if (d <= 0) return "Hari ini";
  if (d === 1) return "Kemarin";
  return new Date(unix * 1000).toLocaleDateString("id-ID", {
    timeZone: WIB,
    weekday: "long",
    day: "numeric",
    month: "long",
    year: "numeric",
  });
}

// ---- Avatar ----

const AVATAR = [
  "bg-accent-soft text-accent",
  "bg-[#e6ecf5] text-st-sudah",
  "bg-[#f6ecdc] text-st-membalas",
  "bg-[#e3f1ea] text-st-minat",
  "bg-[#f3e4e2] text-st-tidak",
  "bg-[#ecebe6] text-ink-2",
];

function initials(name: string) {
  const words = name
    .replace(/[^\p{L}\p{N} ]/gu, " ")
    .trim()
    .split(/\s+/)
    .filter(Boolean);
  if (!words.length) return "#";
  return (words[0][0] + (words[1]?.[0] ?? "")).toUpperCase();
}

function Avatar({ name, seed, size = "md" }: { name: string; seed: string; size?: "md" | "lg" }) {
  let h = 0;
  for (const ch of seed) h = (h * 31 + ch.charCodeAt(0)) >>> 0;
  return (
    <span
      className={cn(
        "flex shrink-0 items-center justify-center rounded-full font-semibold",
        size === "lg" ? "size-10 text-base" : "size-11 text-base",
        AVATAR[h % AVATAR.length],
      )}
      aria-hidden
    >
      {initials(name)}
    </span>
  );
}

// ---- Daftar chat (kiri) ----

function ChatListItem({
  chat,
  active,
  showNumber,
  accounts,
  onClick,
}: {
  chat: InboxChat;
  active: boolean;
  showNumber: boolean;
  accounts: Account[];
  onClick: () => void;
}) {
  const name = displayName(chat);
  const waiting = !chat.last_from_me && chat.last_at > 0;
  return (
    <button
      onClick={onClick}
      className={cn("flex w-full items-center gap-3 px-3 text-left", active ? "bg-paper" : "hover:bg-paper/60")}
      data-chat={chat.chat_id}
    >
      <Avatar name={name} seed={chat.chat_id} />
      <span className="min-w-0 flex-1 border-b border-line py-2.5">
        <span className="flex items-baseline gap-2">
          <span className="min-w-0 flex-1 truncate text-[14px] text-ink">{name}</span>
          <span className={cn("tabular shrink-0 text-xs", waiting ? "font-medium text-accent" : "text-ink-3")}>
            {listTime(chat.last_at)}
          </span>
        </span>
        <span className="mt-0.5 flex items-center gap-1.5 text-ink-2">
          {chat.last_from_me && <Check className="size-3.5 shrink-0 text-ink-3" aria-label="Pesan dari kita" />}
          {chat.last_media && <Image className="size-3.5 shrink-0 text-ink-3" aria-hidden />}
          <span className="min-w-0 flex-1 truncate">{chat.last_body || (chat.last_media ? "Media" : "")}</span>
          {waiting && <span className="size-2.5 shrink-0 rounded-full bg-accent" title="Belum dibalas" />}
        </span>
        {(chat.lead_id || showNumber) && (
          <span className="mt-1 flex items-center gap-2 text-xs text-ink-3">
            {chat.lead_status && <StatusDot status={chat.lead_status} className="shrink-0 whitespace-nowrap" />}
            {chat.lead_label && <span className="min-w-0 truncate">{chat.lead_label}</span>}
            {showNumber && (
              <span className="ml-auto shrink-0 truncate rounded-[4px] bg-paper px-1.5" title="Nomor WA kita">
                {accountLabel(accounts, chat.server, chat.session).split(" · ")[0]}
              </span>
            )}
          </span>
        )}
      </span>
    </button>
  );
}

// ---- Ruang chat (kanan) ----

function Bubble({ m, first }: { m: InboxMessage; first: boolean }) {
  const mine = m.from_me;
  return (
    <div className={cn("flex px-[6%]", mine ? "justify-end" : "justify-start", first ? "mt-2.5" : "mt-0.5")}>
      <div
        className={cn(
          "relative max-w-[65%] rounded-[8px] px-2.5 pt-1.5 pb-1 shadow-[0_1px_0.5px_rgba(0,0,0,0.12)]",
          mine ? "bg-accent-soft" : "bg-surface",
          first && (mine ? "rounded-tr-none" : "rounded-tl-none"),
        )}
        data-from={mine ? "me" : "contact"}
      >
        {m.file && <AttachmentView file={m.file} />}
        {m.has_media && !m.file && (
          <div className="mb-0.5 flex items-center gap-1.5 text-ink-3 italic">
            <Image className="size-3.5" aria-hidden /> Media (buka di HP)
          </div>
        )}
        {m.body && (
          <span className="selectable text-[14px] leading-[19px] break-words whitespace-pre-wrap text-ink">{m.body}</span>
        )}
        <span className="float-right mt-1.5 ml-3 flex translate-y-0.5 items-center gap-0.5 text-[10.5px] text-ink-3">
          {clock(m.ts)}
          {mine && <Check className="size-3" aria-hidden />}
        </span>
      </div>
    </div>
  );
}

function Composer({
  text,
  setText,
  disabled,
  sending,
  onSend,
  onFiles,
  onSaved,
}: {
  text: string;
  setText: (v: string) => void;
  disabled: boolean;
  sending: boolean;
  onSend: () => void;
  onFiles: (files: FileList) => void;
  onSaved: () => void;
}) {
  const ref = useRef<HTMLTextAreaElement>(null);
  const picker = useRef<HTMLInputElement>(null);

  // Tinggi kotak ketik mengikuti isi, paling tinggi 6 baris.
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    el.style.height = "auto";
    el.style.height = Math.min(el.scrollHeight, 6 * 20 + 18) + "px";
  }, [text]);

  function submit() {
    if (!text.trim() || disabled || sending) return;
    onSend();
  }

  function onKey(e: KeyboardEvent<HTMLTextAreaElement>) {
    if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing) {
      e.preventDefault();
      submit();
    }
  }

  return (
    <div className="flex items-end gap-2 border-t border-line bg-paper px-4 py-2.5">
      <input
        ref={picker}
        type="file"
        accept={FILE_TYPES.join(",")}
        className="hidden"
        data-testid="file-input"
        onChange={(e) => {
          if (e.target.files?.length) onFiles(e.target.files);
          e.target.value = ""; // file yang sama boleh dipilih lagi
        }}
      />
      <button
        onClick={() => picker.current?.click()}
        disabled={disabled || sending}
        aria-label="Lampirkan file"
        title="Lampirkan gambar atau PDF (maks 16 MB)"
        className="flex size-[38px] shrink-0 items-center justify-center rounded-full text-ink-2 hover:bg-black/[0.05] disabled:opacity-40"
      >
        <Paperclip className="size-[18px]" />
      </button>
      <button
        onClick={onSaved}
        disabled={disabled || sending}
        aria-label="File tersimpan"
        title="Kirim file yang sudah disimpan"
        className="-ml-1 flex size-[38px] shrink-0 items-center justify-center rounded-full text-ink-2 hover:bg-black/[0.05] disabled:opacity-40"
      >
        <Bookmark className="size-[18px]" />
      </button>
      <textarea
        ref={ref}
        rows={1}
        value={text}
        onChange={(e) => setText(e.target.value)}
        onKeyDown={onKey}
        onPaste={(e) => {
          if (!e.clipboardData.files.length) return; // teks biasa: biarkan
          e.preventDefault();
          onFiles(e.clipboardData.files);
        }}
        disabled={disabled}
        placeholder={disabled ? "Pesan tidak bisa dikirim dari sini" : "Ketik pesan"}
        aria-label="Ketik pesan"
        className="max-h-[140px] min-h-[38px] flex-1 resize-none rounded-[8px] border border-line bg-surface px-3 py-2 text-[14px] leading-5 outline-none placeholder:text-ink-3 focus:border-line-strong disabled:opacity-60"
      />
      <button
        onClick={submit}
        disabled={disabled || sending || !text.trim()}
        aria-label="Kirim"
        className="flex size-[38px] shrink-0 items-center justify-center rounded-full bg-accent text-white transition-colors hover:bg-accent-hover disabled:opacity-40"
      >
        <SendHorizontal className={cn("size-[18px]", sending && "animate-pulse")} />
      </button>
    </div>
  );
}

function EmptyRoom({ count }: { count: number }) {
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

// ---- Halaman ----

export function ChatPage({ onGoAccounts }: { onGoAccounts: () => void }) {
  const guard = useGuard();
  const [accounts, setAccounts] = useState<Account[] | null>(null);
  const [filter, setFilter] = useState(""); // "" = semua nomor, selain itu "server/session"
  const [chats, setChats] = useState<InboxChat[]>([]);
  const [warnings, setWarnings] = useState<string[]>([]);
  const [listError, setListError] = useState("");
  const [showWarn, setShowWarn] = useState(false);
  const [loadingList, setLoadingList] = useState(false);
  const [q, setQ] = useState("");
  const [tab, setTab] = useState<Tab>("all");

  const [selected, setSelected] = useState<InboxChat | null>(null);
  const [messages, setMessages] = useState<InboxMessage[]>([]);
  const [lead, setLead] = useState<Lead | null>(null);
  const [roomError, setRoomError] = useState("");
  const [loadingRoom, setLoadingRoom] = useState(false);
  const [panel, setPanel] = useState(true);

  const [sending, setSending] = useState(false);
  const [sendError, setSendError] = useState("");
  const [cold, setCold] = useState<SendPreview | null>(null);
  const [draft, setDraft] = useState("");
  const [attach, setAttach] = useState<File | SavedFile | null>(null);
  const [picking, setPicking] = useState(false);
  const [dragging, setDragging] = useState(false);

  const scroller = useRef<HTMLDivElement>(null);
  const current = useRef("");
  const stick = useRef(true);

  useEffect(() => {
    guard(api.InboxAccounts())
      .then((a) => setAccounts(a ?? []))
      .catch((e) => {
        setAccounts([]);
        setListError(errorText(e));
      });
  }, [guard]);

  const [fServer, fSession] = useMemo(() => {
    if (!filter) return ["", ""];
    const i = filter.indexOf("/");
    return [filter.slice(0, i), filter.slice(i + 1)];
  }, [filter]);

  const loadChats = useCallback(
    async (quiet = false) => {
      if (!quiet) setLoadingList(true);
      try {
        const r = await guard(api.InboxChats(fServer, fSession));
        setChats(r.chats ?? []);
        setWarnings(r.warnings ?? []);
        setListError("");
      } catch (e) {
        setListError(errorText(e));
      } finally {
        if (!quiet) setLoadingList(false);
      }
    },
    [guard, fServer, fSession],
  );

  const loadRoom = useCallback(
    async (c: InboxChat, quiet = false) => {
      const key = chatKey(c);
      if (!quiet) setLoadingRoom(true);
      try {
        const r = await guard(api.InboxMessages(c.server, c.session, c.chat_id));
        if (current.current !== key) return; // sudah pindah chat
        setMessages(r.messages ?? []);
        setLead(r.lead ?? null);
        setRoomError("");
      } catch (e) {
        if (current.current === key) setRoomError(errorText(e));
      } finally {
        if (current.current === key && !quiet) setLoadingRoom(false);
      }
    },
    [guard],
  );

  // Daftar chat: muat saat nomor berganti, lalu perbarui berkala (tab terlihat saja).
  useEffect(() => {
    if (!accounts?.length) return;
    void loadChats();
    const t = setInterval(() => {
      if (!document.hidden) void loadChats(true);
    }, CHATS_EVERY);
    return () => clearInterval(t);
  }, [accounts, loadChats]);

  // Ruang chat: muat saat chat dipilih, lalu perbarui berkala.
  const selKey = selected ? chatKey(selected) : "";
  useEffect(() => {
    current.current = selKey;
    if (!selected) return;
    setMessages([]);
    setLead(null);
    setRoomError("");
    setSendError("");
    setCold(null);
    setDraft("");
    setAttach(null);
    setPicking(false);
    setDragging(false);
    stick.current = true;
    void loadRoom(selected);
    const t = setInterval(() => {
      if (!document.hidden) void loadRoom(selected, true);
    }, ROOM_EVERY);
    return () => clearInterval(t);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [selKey, loadRoom]);

  // Gulir ke bawah saat chat dibuka atau pesan baru masuk (kalau memang di bawah).
  useEffect(() => {
    const el = scroller.current;
    if (el && stick.current) el.scrollTop = el.scrollHeight;
  }, [messages]);

  const visible = useMemo(() => {
    const needle = q.trim().toLowerCase();
    const digits = needle.replace(/\D/g, "");
    return chats.filter((c) => {
      if (tab === "unreplied" && (c.last_from_me || !c.last_at)) return false;
      if (tab === "leads" && !c.lead_id) return false;
      if (tab === "others" && c.lead_id) return false;
      if (!needle) return true;
      return (
        displayName(c).toLowerCase().includes(needle) ||
        (c.lead_label ?? "").toLowerCase().includes(needle) ||
        (!!digits && c.phone.includes(digits.startsWith("0") ? "62" + digits.slice(1) : digits))
      );
    });
  }, [chats, q, tab]);

  const counts = useMemo(
    () => ({
      all: chats.length,
      unreplied: chats.filter((c) => !c.last_from_me && c.last_at).length,
      leads: chats.filter((c) => c.lead_id).length,
      others: chats.filter((c) => !c.lead_id).length,
    }),
    [chats],
  );

  // Data terbaru chat terpilih (nama, status leads) dari daftar.
  const sel = selected ? (chats.find((c) => chatKey(c) === selKey) ?? selected) : null;

  async function confirmSend(p: SendPreview, text: string) {
    await guard(api.ConfirmMessage(p.confirm_code));
    showSent(text);
    setCold(null);
    setDraft("");
  }

  // Tampilkan kiriman di ruang chat dan daftar tanpa menunggu WAHA.
  function showSent(text: string, result?: SendResult) {
    const media = !!result?.file;
    const ts = Math.floor(Date.now() / 1000);
    stick.current = true;
    setMessages((ms) => [...ms, { id: "baru-" + ts, from_me: true, body: text, ts, has_media: media, file: result?.file }]);
    setChats((cs) =>
      cs
        .map((c) =>
          sel && chatKey(c) === selKey
            ? {
                ...c,
                last_body: text,
                last_from_me: true,
                last_at: ts,
                last_media: media,
              }
            : c,
        )
        .sort((a, b) => b.last_at - a.last_at),
    );
    if (sel) setTimeout(() => void loadRoom(sel, true), 1500);
  }

  function pickFiles(files: FileList) {
    const f = files[0];
    setSendError("");
    if (files.length > 1) return setSendError("Kirim satu file per pesan.");
    if (!FILE_TYPES.includes(f.type)) return setSendError("Format tidak didukung. Pakai JPG, PNG, atau PDF.");
    if (f.size > MAX_FILE_SIZE) return setSendError("File terlalu besar (maksimal 16 MB).");
    setCold(null);
    setAttach(f);
  }

  // Tarik file ke ruang chat. Selalu ditahan supaya browser tidak membuka file.
  function onDrag(e: DragEvent) {
    if (!e.dataTransfer.types.includes("Files")) return;
    e.preventDefault();
    setDragging(!!selected);
  }
  function onDrop(e: DragEvent) {
    if (!e.dataTransfer.files.length) return;
    e.preventDefault();
    setDragging(false);
    if (selected) pickFiles(e.dataTransfer.files);
  }

  // Kontak yang sudah pernah membalas langsung terkirim. Kontak baru (kena jeda
  // nomor) minta konfirmasi dulu, sama seperti kirim dari panel leads.
  async function send() {
    const text = draft.trim();
    if (!sel || !text) return;
    setSending(true);
    setSendError("");
    try {
      const p = await guard(api.PrepareMessage(sel.chat_id, text, sel.server, sel.session));
      if (p.cold) {
        setCold(p);
        return;
      }
      await confirmSend(p, text);
    } catch (e) {
      setSendError(errorText(e));
    } finally {
      setSending(false);
    }
  }

  if (accounts === null) {
    return <div className="p-6 text-ink-3">Memuat nomor WhatsApp…</div>;
  }
  if (!accounts.length) {
    return (
      <div className="flex h-full flex-col items-center justify-center gap-3 bg-paper p-10 text-center">
        <MessagesSquare className="size-12 text-line-strong" strokeWidth={1.25} />
        <div className="text-lg font-semibold">Belum ada nomor yang tampil di Chat</div>
        <p className="max-w-[440px] text-ink-2">
          Halaman ini hanya menampilkan nomor WA yang webhook-nya terpasang ke sistem ini. Pasang webhook di halaman Nomor
          WhatsApp.
        </p>
        {listError && <p className="text-danger">{listError}</p>}
        <Button onClick={onGoAccounts}>Buka Nomor WhatsApp</Button>
      </div>
    );
  }

  const multi = !fSession && accounts.length > 1;

  return (
    <div className="flex h-full min-h-0" onDragOver={onDrag} onDrop={onDrop}>
      {/* Kiri: daftar chat */}
      <section className="flex w-[340px] shrink-0 flex-col border-r border-line bg-surface xl:w-[380px]">
        <header className="flex h-[54px] shrink-0 items-center gap-2 bg-paper px-3">
          <div className="mr-auto text-lg font-semibold">Chat</div>
          <NativeSelect
            aria-label="Filter nomor WA"
            className="h-7 max-w-[190px] text-sm"
            value={filter}
            onChange={(e) => {
              setFilter(e.target.value);
              setSelected(null);
            }}
          >
            <option value="">Semua nomor ({accounts.length})</option>
            {accounts.map((a) => (
              <option key={accKey(a)} value={accKey(a)}>
                {accountLabel(accounts, a.server, a.session)}
                {a.phone ? ` (${a.session})` : ""}
                {a.status !== "WORKING" ? " · mati" : ""}
              </option>
            ))}
          </NativeSelect>
          <Button
            variant="ghost"
            size="icon"
            onClick={() => void loadChats()}
            aria-label="Muat ulang daftar chat"
            title="Muat ulang"
          >
            <RefreshCw className={cn(loadingList && "animate-spin")} />
          </Button>
        </header>

        <div className="shrink-0 space-y-2 border-b border-line px-3 py-2">
          <label className="flex h-8 items-center gap-2 rounded-[7px] bg-paper px-2.5 text-ink-3">
            <Search className="size-3.5 shrink-0" />
            <input
              value={q}
              onChange={(e) => setQ(e.target.value)}
              placeholder="Cari nama, label, atau nomor"
              aria-label="Cari chat"
              className="min-w-0 flex-1 bg-transparent text-ink outline-none placeholder:text-ink-3"
            />
            {q && (
              <button onClick={() => setQ("")} aria-label="Hapus pencarian" className="hover:text-ink">
                <X className="size-3.5" />
              </button>
            )}
          </label>
          <div className="flex flex-wrap gap-1.5" role="tablist" aria-label="Saring chat">
            {TABS.map((t) => (
              <button
                key={t.id}
                role="tab"
                aria-selected={tab === t.id}
                onClick={() => setTab(t.id)}
                className={cn(
                  "rounded-full px-2.5 py-0.5 text-sm",
                  tab === t.id ? "bg-accent-soft font-medium text-accent" : "bg-paper text-ink-2 hover:text-ink",
                )}
              >
                {t.label} <span className="tabular opacity-70">{counts[t.id]}</span>
              </button>
            ))}
          </div>
        </div>

        {listError ? (
          <div className="shrink-0 border-b border-line bg-danger-soft px-3 py-1.5 text-sm text-danger">{listError}</div>
        ) : (
          warnings.length > 0 && (
            <div className="shrink-0 border-b border-line bg-warn-soft px-3 py-1.5 text-sm text-warn">
              <button
                onClick={() => setShowWarn((v) => !v)}
                aria-expanded={showWarn}
                className="flex w-full items-center gap-2 text-left"
              >
                <span className="min-w-0 flex-1 truncate">
                  {warnings.length} nomor tidak bisa dibaca: {warnings.map((w) => w.split(":")[0]).join(", ")}
                </span>
                <span className="shrink-0 underline">{showWarn ? "Tutup" : "Detail"}</span>
              </button>
              {showWarn && (
                <ul className="mt-1.5 max-h-40 list-disc space-y-1 overflow-y-auto pl-4">
                  {warnings.map((w) => (
                    <li key={w}>{w}</li>
                  ))}
                </ul>
              )}
            </div>
          )
        )}

        <div className="min-h-0 flex-1 overflow-y-auto">
          {visible.map((c) => (
            <ChatListItem
              key={chatKey(c)}
              chat={c}
              active={chatKey(c) === selKey}
              showNumber={multi}
              accounts={accounts}
              onClick={() => {
                setSelected(c);
                setPanel(true);
              }}
            />
          ))}
          {!visible.length && (
            <div className="px-4 py-10 text-center text-ink-3">
              {loadingList ? "Memuat chat…" : chats.length ? "Tidak ada chat yang cocok." : "Belum ada chat."}
            </div>
          )}
        </div>
      </section>

      {/* Tengah: ruang chat */}
      <section
        className="relative flex min-w-0 flex-1 flex-col"
        onDragLeave={(e) => {
          if (!e.currentTarget.contains(e.relatedTarget as Node)) setDragging(false);
        }}
      >
        {dragging && sel && (
          <div className="pointer-events-none absolute inset-0 z-10 flex items-center justify-center border-2 border-dashed border-accent bg-accent-soft/80 text-accent">
            Lepas file untuk melampirkan (JPG, PNG, PDF)
          </div>
        )}
        {!sel ? (
          <EmptyRoom count={accounts.length} />
        ) : (
          <>
            <header className="flex h-[54px] shrink-0 items-center gap-3 border-l border-line bg-paper px-4">
              <Avatar name={displayName(sel)} seed={sel.chat_id} size="lg" />
              <div className="min-w-0 flex-1">
                <div className="truncate text-[15px] font-medium">{displayName(sel)}</div>
                <div className="truncate text-sm text-ink-3">
                  {sel.phone ? formatPhone(sel.phone) : "Nomor tersembunyi"}
                  {" · lewat "}
                  {accountLabel(accounts, sel.server, sel.session)}
                  {!sel.lead_id && !lead && " · bukan leads"}
                </div>
              </div>
              {lead && (
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => setPanel((v) => !v)}
                  aria-label={panel ? "Tutup panel leads" : "Buka panel leads"}
                >
                  {panel ? <PanelRightClose /> : <PanelRightOpen />}
                  Leads
                </Button>
              )}
              <Button
                variant="ghost"
                size="icon"
                onClick={() => void loadRoom(sel)}
                aria-label="Muat ulang chat"
                title="Muat ulang"
              >
                <RefreshCw className={cn(loadingRoom && "animate-spin")} />
              </Button>
            </header>

            <div
              ref={scroller}
              onScroll={(e) => {
                const el = e.currentTarget;
                stick.current = el.scrollHeight - el.scrollTop - el.clientHeight < 120;
              }}
              className="min-h-0 flex-1 overflow-y-auto border-l border-line bg-paper py-3"
              style={{
                backgroundImage: "radial-gradient(var(--color-line) 1px, transparent 1px)",
                backgroundSize: "20px 20px",
              }}
            >
              {loadingRoom && !messages.length && <div className="py-10 text-center text-ink-3">Memuat percakapan…</div>}
              {roomError && (
                <div className="mx-auto my-4 w-fit rounded-[6px] bg-danger-soft px-3 py-1.5 text-danger">{roomError}</div>
              )}
              {!loadingRoom && !roomError && !messages.length && (
                <div className="py-10 text-center text-ink-3">Belum ada pesan di chat ini.</div>
              )}
              {messages.map((m, i) => {
                const prev = messages[i - 1];
                const newDay = !prev || dayOf(prev.ts) !== dayOf(m.ts);
                return (
                  <div key={m.id || i}>
                    {newDay && (
                      <div className="my-3 flex justify-center">
                        <span className="rounded-[6px] bg-surface px-3 py-1 text-xs text-ink-2 shadow-[0_1px_0.5px_rgba(0,0,0,0.1)]">
                          {dayLabel(m.ts)}
                        </span>
                      </div>
                    )}
                    <Bubble m={m} first={newDay || !prev || prev.from_me !== m.from_me} />
                  </div>
                );
              })}
            </div>

            {cold && (
              <div className="flex shrink-0 items-center gap-3 border-t border-l border-line bg-warn-soft px-4 py-2 text-sm text-warn">
                <span className="min-w-0 flex-1">
                  <b>Kontak baru.</b> {cold.note}
                </span>
                <Button variant="ghost" size="sm" onClick={() => setCold(null)}>
                  Batal
                </Button>
                <Button
                  variant="primary"
                  size="sm"
                  disabled={sending}
                  onClick={async () => {
                    setSending(true);
                    try {
                      await confirmSend(cold, cold.text);
                    } catch (e) {
                      setSendError(errorText(e));
                    } finally {
                      setSending(false);
                    }
                  }}
                >
                  Tetap kirim
                </Button>
              </div>
            )}
            {sendError && (
              <div className="shrink-0 border-t border-l border-line bg-danger-soft px-4 py-1.5 text-sm text-danger">
                {sendError}
              </div>
            )}
            <div className="border-l border-line">
              <Composer
                text={draft}
                setText={setDraft}
                disabled={!!cold}
                sending={sending}
                onSend={() => void send()}
                onFiles={pickFiles}
                onSaved={() => setPicking(true)}
              />
            </div>
          </>
        )}
      </section>

      {sel && picking && (
        <SavedFilePicker
          onClose={() => setPicking(false)}
          onPick={(f) => {
            setPicking(false);
            setSendError("");
            setCold(null);
            setAttach(f);
          }}
        />
      )}

      {sel && attach && (
        <SendFileDialog
          file={attach}
          initialCaption={draft.trim()}
          to={sel.chat_id}
          server={sel.server}
          session={sel.session}
          recipient={displayName(sel)}
          sender={accountLabel(accounts, sel.server, sel.session)}
          onClose={() => setAttach(null)}
          onSent={(result, caption) => {
            setAttach(null);
            setDraft("");
            setSendError(result.warning ?? "");
            showSent(caption, result);
          }}
        />
      )}

      {/* Kanan: panel leads */}
      {sel && lead && panel && (
        <LeadPanel
          id={lead.id}
          accounts={accounts}
          inChat
          onClose={() => setPanel(false)}
          onChanged={(l) => {
            setLead(l);
            setChats((cs) =>
              cs.map((c) =>
                c.lead_id === l.id
                  ? {
                      ...c,
                      lead_name: l.name,
                      lead_status: l.status,
                      lead_label: l.category,
                    }
                  : c,
              ),
            );
          }}
        />
      )}
    </div>
  );
}
