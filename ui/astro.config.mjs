import { defineConfig } from "astro/config";
import node from "@astrojs/node";

export default defineConfig({
  output: "server",
  adapter: node({ mode: "standalone" }),
  session: false,
  server: { port: 8000, host: true },
  trailingSlash: "never",
  // 導入先のホストはビルド時に決まらない。未設定だと Astro は URL を localhost とみなし、
  // ブラウザの Origin と異なるフォーム POST を拒否する。
  security: {
    allowedDomains: [{ protocol: "http" }, { protocol: "https" }],
  },
});
