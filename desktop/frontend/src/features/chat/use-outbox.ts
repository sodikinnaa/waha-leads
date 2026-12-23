// Semua urusan mengirim dari ruang chat: teks, konfirmasi kontak baru, dan
// lampiran (pilih, tempel, tarik, file tersimpan).

import { useEffect, useState, type DragEvent } from "react";
import { api, errorText, FILE_TYPES, MAX_FILE_SIZE, type InboxChat, type SavedFile, type SendPreview, type SendResult } from "@/lib/api";
import { useGuard } from "@/lib/session";

export function useOutbox(chat: InboxChat | null, key: string, onSent: (text: string, result?: SendResult) => void) {
  const guard = useGuard();
  const [sending, setSending] = useState(false);
  const [error, setError] = useState("");
  const [cold, setCold] = useState<SendPreview | null>(null);
  const [draft, setDraft] = useState("");
  const [attach, setAttach] = useState<File | SavedFile | null>(null);
  const [picking, setPicking] = useState(false);
  const [dragging, setDragging] = useState(false);

  // Ganti chat: mulai dari kosong.
  useEffect(() => {
    if (!key) return;
    setError("");
    setCold(null);
    setDraft("");
    setAttach(null);
    setPicking(false);
    setDragging(false);
  }, [key]);

  async function confirm(p: SendPreview, text: string) {
    await guard(api.ConfirmMessage(p.confirm_code));
    onSent(text);
    setCold(null);
    setDraft("");
  }

  // Kontak yang sudah pernah membalas langsung terkirim. Kontak baru (kena jeda
  // nomor) minta konfirmasi dulu, sama seperti kirim dari panel leads.
  async function send() {
    const text = draft.trim();
    if (!chat || !text) return;
    setSending(true);
    setError("");
    try {
      const p = await guard(api.PrepareMessage(chat.chat_id, text, chat.server, chat.session));
      if (p.cold) {
        setCold(p);
        return;
      }
      await confirm(p, text);
    } catch (e) {
      setError(errorText(e));
    } finally {
      setSending(false);
    }
  }

  async function sendCold() {
    if (!cold) return;
    setSending(true);
    try {
      await confirm(cold, cold.text);
    } catch (e) {
      setError(errorText(e));
    } finally {
      setSending(false);
    }
  }

  function pickFiles(files: FileList) {
    const f = files[0];
    setError("");
    if (files.length > 1) return setError("Kirim satu file per pesan.");
    if (!FILE_TYPES.includes(f.type)) return setError("Format tidak didukung. Pakai JPG, PNG, atau PDF.");
    if (f.size > MAX_FILE_SIZE) return setError("File terlalu besar (maksimal 16 MB).");
    setCold(null);
    setAttach(f);
  }

  function pickSaved(f: SavedFile) {
    setPicking(false);
    setError("");
    setCold(null);
    setAttach(f);
  }

  function fileSent(result: SendResult, caption: string) {
    setAttach(null);
    setDraft("");
    setError(result.warning ?? "");
    onSent(caption, result);
  }

  // Tarik file ke ruang chat. Selalu ditahan supaya browser tidak membuka file.
  function onDragOver(e: DragEvent) {
    if (!e.dataTransfer.types.includes("Files")) return;
    e.preventDefault();
    setDragging(!!chat);
  }
  function onDrop(e: DragEvent) {
    if (!e.dataTransfer.files.length) return;
    e.preventDefault();
    setDragging(false);
    if (chat) pickFiles(e.dataTransfer.files);
  }

  return {
    sending,
    error,
    cold,
    cancelCold: () => setCold(null),
    draft,
    setDraft,
    send,
    sendCold,
    attach,
    closeAttach: () => setAttach(null),
    picking,
    openPicker: () => setPicking(true),
    closePicker: () => setPicking(false),
    pickFiles,
    pickSaved,
    fileSent,
    dragging,
    setDragging,
    onDragOver,
    onDrop,
  };
}
