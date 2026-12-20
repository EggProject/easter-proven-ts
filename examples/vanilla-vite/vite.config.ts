import { defineConfig } from "vite";
import ttsc from "@ttsc/unplugin/vite";

export default defineConfig({
  plugins: [ttsc()],
});
