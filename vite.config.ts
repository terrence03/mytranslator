import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";
import wails from "@wailsio/runtime/plugins/vite";

// https://vite.dev/config/
export default defineConfig({
  plugins: [react(), tailwindcss(), wails("./bindings")],
  clearScreen: false,
  server: {
    // scripts/run-windows.sh --dev 讓 Windows 上的 app 載入這個開發伺服器
    host: "127.0.0.1",
    port: 9245,
    strictPort: true,
  },
});
