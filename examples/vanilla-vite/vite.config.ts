import { defineConfig } from "vite";
import path from "node:path";
import ttsc from "@ttsc/unplugin/vite";

export default defineConfig({
  plugins: [ttsc()],
  resolve: { alias: { "@": path.join(import.meta.dirname, "src") } },
});
