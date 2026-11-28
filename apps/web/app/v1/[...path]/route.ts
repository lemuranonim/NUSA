import { getVercelOidcToken } from "@vercel/oidc";
import { createInvocationProvider, proxyBackend } from "../../../lib/backend-proxy";

export const runtime = "nodejs";
export const dynamic = "force-dynamic";
export const maxDuration = 30;

const dependencies = { fetch, oidcToken: () => getVercelOidcToken() };
const invocation = createInvocationProvider(dependencies);

function handle(request: Request) {
  return proxyBackend(request, process.env, { ...dependencies, invocation });
}

export { handle as GET, handle as HEAD, handle as POST, handle as PUT, handle as PATCH, handle as DELETE, handle as OPTIONS };
