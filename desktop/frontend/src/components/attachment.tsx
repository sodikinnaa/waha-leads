// Tampilan file yang kita kirim: gambar sebagai pratinjau kecil, dokumen
// sebagai baris nama file. Diklik = unduh / simpan.

import { Download, FileText } from "lucide-react";
import { useEffect, useState } from "react";
import { api, errorText, type Attachment } from "@/lib/api";
import { useGuard } from "@/lib/session";

export function formatSize(bytes: number) {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1 << 20) return `${Math.round(bytes / 1024)} KB`;
  return `${(bytes / (1 << 20)).toLocaleString("id-ID", { maximumFractionDigits: 1 })} MB`;
}

export function AttachmentView({ file }: { file: Attachment }) {
  const guard = useGuard();
  const image = file.mimetype.startsWith("image/");
  const [url, setUrl] = useState("");
  const [error, setError] = useState("");

  useEffect(() => {
    if (!image) return;
    let alive = true;
    setError("");
    guard(api.FileURL(file.id))
      .then((u) => alive && setUrl(u))
      .catch((e) => alive && setError(errorText(e)));
    return () => {
      alive = false;
    };
  }, [file.id, image, guard]);

  const open = () => {
    setError("");
    guard(api.SaveFile(file.id, file.name)).catch((e) => setError(errorText(e)));
  };

  return (
    <div className="mb-1" data-file={file.name}>
      {image && url ? (
        <button onClick={open} title={`Unduh ${file.name}`} className="block">
          <img src={url} alt={file.name} className="max-h-60 min-h-10 max-w-full rounded-[6px]" />
        </button>
      ) : (
        <button
          onClick={open}
          title={`Unduh ${file.name}`}
          className="flex w-full min-w-[200px] items-center gap-2 rounded-[6px] bg-black/[0.04] px-2.5 py-2 text-left hover:bg-black/[0.08]"
        >
          <FileText className="size-5 shrink-0 text-ink-3" aria-hidden />
          <span className="min-w-0 flex-1">
            <span className="block truncate text-[13px] text-ink">{file.name}</span>
            <span className="block text-xs text-ink-3">{formatSize(file.size)}</span>
          </span>
          <Download className="size-4 shrink-0 text-ink-3" aria-hidden />
        </button>
      )}
      {error && <div className="mt-1 text-xs text-danger">{error}</div>}
    </div>
  );
}
