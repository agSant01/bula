export const wordCount = 6;

// tokenPrefix is the format version in encoded text.
const tokenPrefix = "bula1-";
const legacyTokenPrefix = "bulla1-";
const secretBytes = 32;

// BadSecret carries a message for the person who typed or pasted something.
export class BadSecret extends Error {}

export function splitWords(text) {
  return text.toLowerCase().split(/[^a-z]+/).filter(Boolean);
}

function tokenBody(text) {
  const compact = text.replace(/\s/g, "");
  if (compact.startsWith(tokenPrefix)) {
    return compact.slice(tokenPrefix.length);
  }
  if (compact.startsWith(legacyTokenPrefix)) {
    return compact.slice(legacyTokenPrefix.length);
  }
  return "";
}

export function isToken(text) {
  const compact = text.replace(/\s/g, "");
  return compact.startsWith(tokenPrefix) || compact.startsWith(legacyTokenPrefix);
}

// secretIn returns the token, or the part of a link after "#", or "".
export function secretIn(text) {
  return isToken(text) ? text.trim() : text.slice(text.indexOf("#") + 1 || text.length).trim();
}

// tokenPhrase matches Token.Phrase in internal/auth/token.go.
export function tokenPhrase(token, passphrase) {
  let data = "";
  try {
    data = atob(tokenBody(token).replace(/-/g, "+").replace(/_/g, "/"));
  } catch {
    // Too short, so refused below.
  }
  if (!isToken(token) || data.length <= secretBytes) {
    throw new BadSecret("The token is damaged or incomplete. Copy all of it again.");
  }
  const typed = passphrase.toUpperCase().replace(/[\s-]/g, "").replace(/O/g, "0").replace(/[IL]/g, "1");
  if (!/^[0-9A-HJKMNP-TV-Z]{15}$/.test(typed)) {
    throw new BadSecret("The passphrase has 15 letters and digits, in three groups of five.");
  }
  const secret = Array.from(data.slice(0, secretBytes), (c) => c.charCodeAt(0).toString(16).padStart(2, "0")).join("");
  return secret + ":" + typed;
}

// showCodeField turns one input into a PIN or a passphrase field.
export function showCodeField(label, input, needsToken) {
  label.textContent = needsToken ? "Passphrase" : "PIN";
  input.inputMode = needsToken ? "text" : "numeric";
  input.placeholder = needsToken ? "XXXXX-XXXXX-XXXXX" : "";
  input.classList.toggle("is-pin", !needsToken);
}
