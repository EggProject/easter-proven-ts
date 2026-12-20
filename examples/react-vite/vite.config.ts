import ttsc from "@ttsc/unplugin/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

// ttsc() runs @ts-contracts/plugin (proofs and runtime checks) on every
// TypeScript module before Vite strips the types.
export default defineConfig({
  plugins: [ttsc(), react()],
});
