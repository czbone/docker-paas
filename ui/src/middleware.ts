import { defineMiddleware } from "astro:middleware";

const hopByHop = new Set([
  "connection",
  "keep-alive",
  "proxy-authenticate",
  "proxy-authorization",
  "te",
  "trailers",
  "transfer-encoding",
  "upgrade",
  "host",
  "content-length",
]);

export const onRequest = defineMiddleware(async (context, next) => {
  const { request, url } = context;
  if (!url.pathname.startsWith("/api/")) {
    return next();
  }
  const base = process.env.CONTROL_PLANE_URL ?? "http://127.0.0.1:8080";
  const target = new URL(url.pathname + url.search, base);
  const headers = new Headers();
  request.headers.forEach((value, key) => {
    if (!hopByHop.has(key.toLowerCase())) {
      headers.append(key, value);
    }
  });
  const init: RequestInit & { duplex?: "half" } = {
    method: request.method,
    headers,
    redirect: "manual",
  };
  if (request.method !== "GET" && request.method !== "HEAD") {
    init.body = request.body;
    init.duplex = "half";
  }
  const upstream = await fetch(target, init);
  const out = new Headers();
  upstream.headers.forEach((value, key) => {
    const lower = key.toLowerCase();
    if (lower === "set-cookie" || hopByHop.has(lower)) {
      return;
    }
    out.append(key, value);
  });
  const cookies = typeof upstream.headers.getSetCookie === "function" ? upstream.headers.getSetCookie() : [];
  const secure = uiReceivedHTTPS(request, url);
  for (const cookie of cookies) {
    out.append("set-cookie", withCookieSecure(cookie, secure));
  }
  return new Response(upstream.body, { status: upstream.status, headers: out });
});

function uiReceivedHTTPS(request: Request, url: URL): boolean {
  const host = request.headers.get("host") ?? "";
  if (host.endsWith(":8000") || url.port === "8000") {
    return false;
  }
  const forwarded = request.headers.get("x-forwarded-proto");
  if (forwarded) {
    return forwarded.split(",")[0]?.trim().toLowerCase() === "https";
  }
  return url.protocol === "https:";
}

function withCookieSecure(cookie: string, secure: boolean): string {
  const parts = cookie.split(";").map((part) => part.trim()).filter((part) => part && part.toLowerCase() !== "secure");
  if (secure) {
    parts.push("Secure");
  }
  return parts.join("; ");
}
