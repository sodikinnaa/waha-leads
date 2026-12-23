// Daftar balasan cepat di atas kotak ketik.

import { Plus, Settings2 } from "lucide-react";
import { useEffect, useRef } from "react";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";
import { fillQuick } from "./quick-reply";
import type { QuickPicker } from "./use-quick-picker";

export function QuickReplyPicker({ quick }: { quick: QuickPicker }) {
  const { list, items, active, query, error } = quick;
  const box = useRef<HTMLUListElement>(null);

  useEffect(() => {
    box.current?.querySelector('[aria-selected="true"]')?.scrollIntoView({ block: "nearest" });
  }, [active, items.length]);

  return (
    <div
      className="absolute right-4 bottom-full left-4 z-20 mb-1 overflow-hidden rounded-[8px] border border-line-strong bg-surface shadow-[0_8px_30px_rgba(0,0,0,0.12)]"
      data-testid="quick-picker"
      // Klik di dalam picker tidak boleh memindahkan fokus dari kotak ketik.
      onMouseDown={(e) => e.preventDefault()}
    >
      <div className="border-b border-line px-3 py-1.5 text-sm text-ink-3">
        Balasan cepat · ↑↓ pilih, Enter/Tab sisipkan, Esc tutup
      </div>
      {error && <p className="px-3 py-2 text-sm text-danger">{error}</p>}
      {!error && !list && <p className="px-3 py-2 text-ink-3">Memuat…</p>}
      {list?.length === 0 && <p className="px-3 py-2 text-ink-3">Belum ada balasan cepat.</p>}
      {!!list?.length && !items.length && <p className="px-3 py-2 text-ink-3">Tidak ada yang cocok dengan /{query}.</p>}
      <ul ref={box} id="quick-replies" role="listbox" aria-label="Balasan cepat" className="max-h-56 overflow-y-auto">
        {items.map((r, i) => (
          <li
            key={r.id}
            id={`quick-reply-${r.id}`}
            role="option"
            aria-selected={i === active}
            onMouseMove={() => i !== active && quick.highlight(i)}
            onClick={() => quick.insert(r)}
            className={cn("flex cursor-pointer items-baseline gap-3 px-3 py-1.5", i === active && "bg-accent-soft")}
          >
            <span className="shrink-0 font-mono text-sm font-medium text-accent">/{r.shortcut}</span>
            <span className="min-w-0 flex-1 truncate text-ink-2">{fillQuick(r.body, quick.fill)}</span>
          </li>
        ))}
      </ul>
      <div className="flex justify-end gap-1 border-t border-line px-2 py-1">
        <Button variant="ghost" size="sm" onClick={() => quick.add(items.length ? "" : query)}>
          <Plus />
          Tambah
        </Button>
        <Button variant="ghost" size="sm" onClick={quick.manage}>
          <Settings2 />
          Kelola
        </Button>
      </div>
    </div>
  );
}
