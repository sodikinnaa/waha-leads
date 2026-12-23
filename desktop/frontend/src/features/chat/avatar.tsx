import { cn } from "@/lib/utils";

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

export function Avatar({ name, seed, size = "md" }: { name: string; seed: string; size?: "md" | "lg" }) {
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
