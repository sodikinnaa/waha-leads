// Nama yang tampil di aplikasi. Atur lewat VITE_BRAND_NAME saat build,
// misalnya VITE_BRAND_NAME="Nama Usaha" npm run build.
export const brandName: string = import.meta.env.VITE_BRAND_NAME?.trim() || "WAHA Leads";
