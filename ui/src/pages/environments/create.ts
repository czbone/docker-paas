import type { APIRoute } from "astro";

export const prerender = false;

function controlPlane(): string {
  return process.env.CONTROL_PLANE_URL ?? "http://127.0.0.1:8080";
}

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const name = String(form.get("name") ?? "").trim();
  const response = await fetch(controlPlane() + "/api/v1/platform-environments", {
    method: "POST",
    headers: {
      accept: "application/json",
      "content-type": "application/json",
      cookie: request.headers.get("cookie") ?? "",
    },
    body: JSON.stringify({ name }),
  });
  if (response.status === 401) {
    return redirect("/login");
  }
  const body = (await response.json().catch(() => ({}))) as {
    code?: string;
    agent_token?: string;
    environment?: { id?: string };
  };
  if (!response.ok || !body.environment?.id || !body.agent_token) {
    const code = body.code || "error";
    return redirect(`/environments/new?error=${encodeURIComponent(code)}&name=${encodeURIComponent(name)}`);
  }
  cookies.set("docker_paas_new_agent_token", body.agent_token, {
    httpOnly: true,
    sameSite: "lax",
    path: "/environments/created",
    maxAge: 120,
  });
  return redirect(`/environments/created?id=${encodeURIComponent(body.environment.id)}`);
};
