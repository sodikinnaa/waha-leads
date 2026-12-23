// Keadaan picker "/": daftar balasan cepat, sorotan, tombol keyboard, dan
// dialog kelola. Menyisipkan hanya mengisi kotak ketik, tidak pernah mengirim.

import { useCallback, useEffect, useState, type FocusEvent, type KeyboardEvent, type RefObject } from "react";
import { api, errorText, type QuickReply } from "@/lib/api";
import { useGuard } from "@/lib/session";
import { fillQuick, matchQuick, quickQuery, type Fill } from "./quick-reply";

export type QuickPicker = ReturnType<typeof useQuickPicker>;

export function useQuickPicker({
  text,
  setText,
  disabled,
  fill,
  input,
}: {
  text: string;
  setText: (v: string) => void;
  disabled: boolean;
  fill: Fill;
  input: RefObject<HTMLTextAreaElement | null>;
}) {
  const guard = useGuard();
  const [list, setList] = useState<QuickReply[] | null>(null); // null = belum dimuat
  const [error, setError] = useState("");
  const [focused, setFocused] = useState(false);
  const [dismissed, setDismissed] = useState(false);
  const [cursor, setCursor] = useState({ query: "", index: 0 });
  // Dialog kelola: "list" atau balasan yang sedang dibuat/diubah.
  const [editing, setEditing] = useState<"list" | QuickReply | null>(null);

  const query = quickQuery(text);
  const open = query !== null && !dismissed && focused && !disabled;
  const items = query === null ? [] : matchQuick(list ?? [], query);
  const active = cursor.query === query ? Math.max(0, Math.min(cursor.index, items.length - 1)) : 0;

  const reload = useCallback(async () => {
    try {
      setList((await guard(api.QuickReplies())) ?? []);
      setError("");
    } catch (e) {
      setError(errorText(e));
    }
  }, [guard]);

  // Muat ulang tiap picker dibuka, supaya perubahan dari perangkat lain ikut.
  useEffect(() => {
    if (open) void reload();
  }, [open, reload]);

  // Esc berlaku sampai "/" dihapus.
  useEffect(() => {
    if (query === null) setDismissed(false);
  }, [query]);

  const highlight = (index: number) => setCursor({ query: query ?? "", index });

  function insert(r: QuickReply) {
    const body = fillQuick(r.body, fill);
    setText(body);
    setDismissed(true);
    requestAnimationFrame(() => {
      input.current?.focus();
      input.current?.setSelectionRange(body.length, body.length);
    });
  }

  /** true = tombol sudah ditangani picker. */
  function onKey(e: KeyboardEvent<HTMLTextAreaElement>) {
    if (!open || e.nativeEvent.isComposing) return false;
    const pick = (e.key === "Enter" || e.key === "Tab") && !e.shiftKey;
    if (e.key === "Escape") setDismissed(true);
    else if ((e.key === "ArrowDown" || e.key === "ArrowUp") && items.length)
      highlight((active + (e.key === "ArrowDown" ? 1 : items.length - 1)) % items.length);
    else if (pick && items.length) insert(items[active]);
    else if (!(pick && e.key === "Enter")) return false; // Enter tanpa hasil: ditahan saja
    e.preventDefault();
    return true;
  }

  // Dialog tanpa tombol pemicu tidak mengembalikan fokus sendiri.
  function close() {
    setEditing(null);
    requestAnimationFrame(() => input.current?.focus());
  }

  async function save(r: QuickReply) {
    await guard(api.SaveQuickReply(r));
    await reload();
  }

  async function remove(id: number) {
    await guard(api.DeleteQuickReply(id));
    await reload();
  }

  return {
    open,
    query: query ?? "",
    list,
    items,
    active,
    error,
    fill,
    highlight,
    insert,
    onKey,
    editing,
    manage: () => setEditing("list"),
    add: (shortcut = "") => setEditing({ id: 0, shortcut, body: "" }),
    edit: setEditing,
    close,
    save,
    remove,
    /** Dipasang di pembungkus kotak ketik: picker tutup kalau fokus pergi. */
    focusProps: {
      onFocus: () => setFocused(true),
      onBlur: (e: FocusEvent<HTMLElement>) => {
        if (!e.currentTarget.contains(e.relatedTarget)) setFocused(false);
      },
    },
  };
}
