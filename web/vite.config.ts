import { defineConfig } from "vite";

export default defineConfig({
  // `npm run dev` uses a Pandarun server on its default address.
  server: { proxy: { "/api": "http://127.0.0.1:8080" } },
});
