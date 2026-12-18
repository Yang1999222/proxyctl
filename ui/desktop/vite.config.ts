import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";

const proxyTarget = process.env.PROXYCTL_SERVE_URL ?? "http://127.0.0.1:8765";
const proxyToken =
  process.env.PROXYCTL_SERVE_TOKEN ?? process.env.VITE_PROXYCTL_SERVE_TOKEN ?? "";

export default defineConfig({
  plugins: [react(), tailwindcss()],
  base: "/",
  server: {
    port: 5173,
    proxy: {
      "/api": {
        target: proxyTarget,
        changeOrigin: true,
        configure: (proxy) => {
          if (!proxyToken) return;
          proxy.on("proxyReq", (proxyReq) => {
            proxyReq.setHeader("Authorization", `Bearer ${proxyToken}`);
          });
        },
      },
    },
  },
  build: {
    outDir: "dist",
    emptyOutDir: true,
  },
});