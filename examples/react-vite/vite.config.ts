import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import ttsc from "@ttsc/unplugin/vite";

// The ttsc plugin runs @easter-proven-ts/plugin (proofs and runtime checks) on every TypeScript module before Vite strips the types.
export default defineConfig({
  plugins: [ttsc(), react()],
});
