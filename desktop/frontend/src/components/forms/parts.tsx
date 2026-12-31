// Potongan kecil yang dipakai bersama di halaman formulir.
import { type ReactNode } from "react";
import { FORM_STATUS, type FormStatus } from "@/lib/forms";
import { cn } from "@/lib/utils";

export function FormStatusLabel({ status }: { status: FormStatus }) {
  const s = FORM_STATUS[status];
  return (
    <span className="inline-flex items-center gap-1.5 whitespace-nowrap">
      <span className={cn("size-[7px] rounded-full", s.dot)} />
      {s.label}
    </span>
  );
}

export function Check({ checked, onChange, children, hint, disabled }: { checked: boolean; onChange: (v: boolean) => void; children: ReactNode; hint?: ReactNode; disabled?: boolean }) {
  return (
    <label className={cn("flex items-start gap-2", disabled && "opacity-60")}>
      <input type="checkbox" className="mt-[3px] accent-accent" checked={checked} disabled={disabled} onChange={(e) => onChange(e.target.checked)} />
      <span>
        {children}
        {hint && <span className="block text-sm text-ink-3">{hint}</span>}
      </span>
    </label>
  );
}

export function TabBar<T extends string>({ tabs, value, onChange, label }: { tabs: { id: T; label: string; count?: number }[]; value: T; onChange: (v: T) => void; label: string }) {
  return (
    <nav aria-label={label} className="flex gap-1 overflow-x-auto border-b border-line px-4">
      {tabs.map((t) => (
        <button
          key={t.id}
          aria-current={value === t.id ? "page" : undefined}
          onClick={() => onChange(t.id)}
          className={cn("-mb-px border-b-2 px-2 py-2 whitespace-nowrap", value === t.id ? "border-accent font-medium text-ink" : "border-transparent text-ink-2 hover:text-ink")}
        >
          {t.label}
          {t.count ? <span className="tabular ml-1.5 text-ink-3">{t.count}</span> : null}
        </button>
      ))}
    </nav>
  );
}

/** Kelompok pengaturan: judul di kiri, isian di kanan; bertumpuk di layar sempit. */
export function Group({ title, note, children }: { title: string; note?: ReactNode; children: ReactNode }) {
  return (
    <section className="grid gap-3 border-b border-line py-5 first:pt-0 last:border-0 md:grid-cols-[200px_minmax(0,1fr)] md:gap-6">
      <div>
        <h2 className="font-medium">{title}</h2>
        {note && <p className="mt-0.5 text-sm text-ink-3">{note}</p>}
      </div>
      <div className="min-w-0 space-y-3">{children}</div>
    </section>
  );
}

export function Failure({ children }: { children: ReactNode }) {
  return children ? (
    <p role="alert" className="text-danger">
      {children}
    </p>
  ) : null;
}
