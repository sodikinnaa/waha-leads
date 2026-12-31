import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { BrandProvider } from "@/lib/brand";
import App from "./App";
import "./index.css";

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <BrandProvider>
      <App />
    </BrandProvider>
  </StrictMode>,
);
