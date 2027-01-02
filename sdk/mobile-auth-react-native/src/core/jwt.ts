/**
 * Read a JWT's claims without checking the signature. Used only for the ID
 * token, which the core receives directly from the token endpoint over TLS
 * (OpenID Connect Core 3.1.3.7 allows TLS server validation instead of the
 * signature in that case). Never use this to trust a token from elsewhere.
 */
export function decodeJwtClaims(token: string): Record<string, unknown> {
  const parts = token.split(".");
  if (parts.length < 2) throw new Error("Malformed JWT");
  const payload = parts[1]!.replace(/-/g, "+").replace(/_/g, "/");
  const padded = payload + "=".repeat((4 - (payload.length % 4)) % 4);
  return JSON.parse(utf8Decode(base64Decode(padded))) as Record<string, unknown>;
}

const ALPHABET = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";

function base64Decode(input: string): Uint8Array {
  const clean = input.replace(/=+$/, "");
  const out: number[] = [];
  let buffer = 0;
  let bits = 0;
  for (const ch of clean) {
    const value = ALPHABET.indexOf(ch);
    if (value < 0) throw new Error("Malformed JWT");
    buffer = (buffer << 6) | value;
    bits += 6;
    if (bits >= 8) {
      bits -= 8;
      out.push((buffer >> bits) & 0xff);
    }
  }
  return Uint8Array.from(out);
}

function utf8Decode(bytes: Uint8Array): string {
  if (typeof TextDecoder === "function") return new TextDecoder().decode(bytes);
  let encoded = "";
  for (const b of bytes) encoded += `%${b.toString(16).padStart(2, "0")}`;
  return decodeURIComponent(encoded);
}
