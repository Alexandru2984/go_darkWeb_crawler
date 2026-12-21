export const readCookie = (cookieString, name) => {
  const escaped = name.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  const match = cookieString.match(new RegExp(`(?:^|; )${escaped}=([^;]*)`));
  if (!match) return "";
  try {
    return decodeURIComponent(match[1]);
  } catch {
    return "";
  }
};

export const csrfHeaders = (
  method,
  cookieString = globalThis.document?.cookie || "",
) => {
  if (!method || method.toUpperCase() === "GET") return {};
  const token = readCookie(cookieString, "os_csrf");
  return token ? { "X-CSRF-Token": token } : {};
};

/**
 * mayHaveSession reports whether asking the server about a session is worth a
 * request. The server issues and expires the HttpOnly session cookie together
 * with this readable one, so without it there is nothing to ask about. Skipping
 * the call spares every anonymous visitor a guaranteed 401 round trip, which is
 * seconds over a Tor circuit.
 */
export const mayHaveSession = (
  cookieString = globalThis.document?.cookie || "",
) => readCookie(cookieString, "os_csrf") !== "";
