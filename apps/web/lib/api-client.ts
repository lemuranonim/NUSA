"use client";
import { authClient } from "./auth-client";

// Existing screens consume their domain DTOs; transport metadata and errors
// are normalized here so the whole application follows one API contract.
export async function gameFetch(input: RequestInfo | URL, init: RequestInit = {}): Promise<Response> {
  const headers = new Headers(init.headers);
  const client = await authClient();
  if (client) {
    const { data, error } = await client.auth.getSession();
    if (error) throw error;
    if (data.session) headers.set("Authorization", `Bearer ${data.session.access_token}`);
  }
  headers.set("Accept-Language", typeof window !== "undefined" && localStorage.getItem("nusa-locale") === "en" ? "en-US" : "id-ID");
  const response = await fetch(input, { ...init, headers, credentials: "same-origin" });
  const read = response.json.bind(response);
  response.json = async () => {
    const value = await read();
    if (value && typeof value === "object" && value.error && typeof value.error === "object") {
      return { ...value, error: String(value.error.code || "internal_error").toLowerCase(), request_id: value.error.request_id, retryable: value.error.retryable };
    }
    return value && typeof value === "object" && "data" in value && value.meta ? value.data : value;
  };
  return response;
}
