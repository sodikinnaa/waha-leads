// Isi percakapan: gelembung pesan dengan pemisah tanggal, ikut gulir ke bawah.

import { useEffect, useRef, type MutableRefObject } from "react";
import type { InboxMessage } from "@/lib/api";
import { Bubble } from "./bubble";
import { dayLabel, dayOf } from "./time";

export function MessageList({
  messages,
  loading,
  error,
  stick,
}: {
  messages: InboxMessage[];
  loading: boolean;
  error: string;
  /** true = posisi gulir sedang di bawah, jadi ikut turun saat ada pesan baru. */
  stick: MutableRefObject<boolean>;
}) {
  const scroller = useRef<HTMLDivElement>(null);

  // Gulir ke bawah saat chat dibuka atau pesan baru masuk (kalau memang di bawah).
  useEffect(() => {
    const el = scroller.current;
    if (el && stick.current) el.scrollTop = el.scrollHeight;
  }, [messages, stick]);

  return (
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
      {loading && !messages.length && <div className="py-10 text-center text-ink-3">Memuat percakapan…</div>}
      {error && <div className="mx-auto my-4 w-fit rounded-[6px] bg-danger-soft px-3 py-1.5 text-danger">{error}</div>}
      {!loading && !error && !messages.length && (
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
  );
}
