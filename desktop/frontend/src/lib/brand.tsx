// Branding global: nama, logo, ikon, dan warna diambil dari server.
import { createContext, useCallback, useContext, useEffect, useState, type ReactNode } from "react";
import { api, isWeb } from "./api";

export interface Brand {
  brand_name: string;
  app_name: string;
  tagline: string;
  description: string;
  logo_url: string;
  logo_dark_url: string;
  favicon_url: string;
  og_image_url: string;
  primary: string;
  primary_hover: string;
  primary_soft: string;
  secondary: string;
  footer_text: string;
  copyright_text: string;
  meta_title: string;
  meta_description: string;
  language: string;
  support_email: string;
  support_whatsapp: string;
  privacy_url: string;
  terms_url: string;
}

const FALLBACK = { brand_name: "WAHA Leads", app_name: "Admin leads", logo_url: "" } as Brand;

/** Dipasang server ke index.html, jadi halaman login langsung benar. */
function embedded(): Brand {
  try {
    return JSON.parse(document.getElementById("brand")!.textContent!) as Brand;
  } catch {
    return FALLBACK;
  }
}

function apply(b: Brand) {
  document.title = b.brand_name === b.app_name ? b.app_name : `${b.brand_name} | ${b.app_name}`;
  const root = document.documentElement.style;
  if (b.primary) {
    root.setProperty("--color-accent", b.primary);
    root.setProperty("--color-accent-hover", b.primary_hover);
    root.setProperty("--color-accent-soft", b.primary_soft);
  }
  const icon = document.querySelector<HTMLLinkElement>('link[rel="icon"]');
  if (icon && isWeb) icon.href = b.favicon_url || "/dashboard/icon.svg";
}

const Context = createContext<{ brand: Brand; reload: () => void; asset: (url: string) => string }>({ brand: FALLBACK, reload: () => {}, asset: (u) => u });
export const useBrand = () => useContext(Context);

export function BrandProvider({ children }: { children: ReactNode }) {
  const [brand, setBrand] = useState(embedded);
  const [origin, setOrigin] = useState("");
  const reload = useCallback(() => {
    if (!isWeb) void api.GetSettings().then((s) => setOrigin(s.baseUrl.replace(/\/$/, "")));
    (api.Call("GET", "/brand.json") as Promise<Brand>)
      .then((b) => {
        setBrand(b);
        apply(b);
      })
      .catch(() => {});
  }, []);
  // Desktop dan mode contoh tidak punya index.html dari server.
  useEffect(() => {
    if (!isWeb) reload();
  }, [reload]);
  const asset = useCallback((url: string) => (url.startsWith("/") ? origin + url : url), [origin]);
  return <Context.Provider value={{ brand, reload, asset }}>{children}</Context.Provider>;
}

/** Logo, atau nama brand kalau belum ada logo. */
export function BrandMark({ className }: { className?: string }) {
  const { brand, asset } = useBrand();
  return brand.logo_url ? (
    <img src={asset(brand.logo_url)} alt={brand.brand_name} className={"max-h-9 max-w-full object-contain object-left " + (className ?? "")} />
  ) : (
    <div className={"text-sm font-semibold tracking-[0.08em] break-words text-accent uppercase " + (className ?? "")}>{brand.brand_name}</div>
  );
}
