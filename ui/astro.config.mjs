import { defineConfig } from "astro/config";
import node from "@astrojs/node";

export default defineConfig({
  output: "server",
  adapter: node({ mode: "standalone" }),
  session: false,
  server: { port: 8000, host: true },
  trailingSlash: "never",
});
