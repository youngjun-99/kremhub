import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";

// Dev server proxies console calls to :5001 and registry calls to :5000.
export default defineConfig({
  plugins: [react(), tailwindcss()],
  server: {
    proxy: {
      "/api": "http://localhost:5001",
      "/healthz": "http://localhost:5001",
      "/v2": "http://localhost:5000",
    },
  },
});
