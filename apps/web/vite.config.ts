import { defineConfig } from "vite";
const options = {
  host: "127.0.0.1",
  port: 5173,
  strictPort: true,
  cors: false,
  headers: { "X-Frame-Options": "DENY", "Referrer-Policy": "no-referrer" },
  proxy: { "^/v1/": "http://127.0.0.1:18080" },
};
export default defineConfig({ server: options, preview: options });
