const nonceSize = 12;
const tagSize = 16;
const maxFrame = 64 * 1024 + nonceSize + tagSize;

const text = new TextEncoder();
const hash = "SHA-384";

// deriveKeys matches DeriveKeys in internal/auth/keys.go. Only the proof is sent.
export async function deriveKeys(phrase, saltHex) {
  const salt = Uint8Array.from(saltHex.match(/../g), (pair) => parseInt(pair, 16));
  const typed = await crypto.subtle.importKey("raw", text.encode(phrase), "PBKDF2", false, ["deriveBits"]);
  const master = await crypto.subtle.deriveBits({ name: "PBKDF2", hash, salt, iterations: 210000 }, typed, 384);
  const base = await crypto.subtle.importKey("raw", master, "HKDF", false, ["deriveBits", "deriveKey"]);
  const proof = new Uint8Array(await crypto.subtle.deriveBits(hkdf("bula-auth"), base, 256));
  const files = await crypto.subtle.deriveBits(hkdf("bula-files"), base, 256);
  return {
    proof: Array.from(proof, (b) => b.toString(16).padStart(2, "0")).join(""),
    shareKey: await crypto.subtle.importKey("raw", files, "HKDF", false, ["deriveKey"]),
    master: base,
  };
}

// pinProof matches PinProof in internal/auth/pinproof.go. The PIN is not sent.
function canonicalRequest(session, seq, method, path, query, bodyHash) {
  return ["v1", session, String(seq), method, path, query, bodyHash].join("\n");
}

async function bodyHash(body) {
  if (!body || (body.byteLength !== undefined && body.byteLength === 0) || body.length === 0) return "";
  const buf = body instanceof ArrayBuffer ? body : await new Response(body).arrayBuffer();
  const sum = new Uint8Array(await crypto.subtle.digest(hash, buf));
  return Array.from(sum, (b) => b.toString(16).padStart(2, "0")).join("");
}

export async function requestMac(phrase, saltHex, session, seq, method, path, query, body) {
  const keys = await deriveKeys(phrase, saltHex);
  const pinKey = new Uint8Array(
    await crypto.subtle.deriveBits(hkdf("bula-request"), keys.master, 256),
  );
  const hmacKey = await crypto.subtle.importKey("raw", pinKey, { name: "HMAC", hash }, false, ["sign"]);
  const msg = text.encode(canonicalRequest(session, seq, method, path, query, await bodyHash(body)));
  const sig = new Uint8Array(await crypto.subtle.sign("HMAC", hmacKey, msg));
  return Array.from(sig, (b) => b.toString(16).padStart(2, "0")).join("");
}

export async function pinProof(phrase, pin, saltHex, nonceHex) {
  const keys = await deriveKeys(phrase, saltHex);
  const nonce = Uint8Array.from(nonceHex.match(/../g), (pair) => parseInt(pair, 16));
  const pinKey = new Uint8Array(
    await crypto.subtle.deriveBits(hkdf("bula-pin-unlock"), keys.master, 256),
  );
  const hmacKey = await crypto.subtle.importKey("raw", pinKey, { name: "HMAC", hash }, false, ["sign"]);
  const pinBytes = text.encode(pin);
  const msg = new Uint8Array(nonce.length + pinBytes.length);
  msg.set(nonce);
  msg.set(pinBytes, nonce.length);
  const sig = new Uint8Array(await crypto.subtle.sign("HMAC", hmacKey, msg));
  return Array.from(sig, (b) => b.toString(16).padStart(2, "0")).join("");
}

function hkdf(info) {
  return { name: "HKDF", hash, salt: new Uint8Array(48), info: text.encode(info) };
}

// sealBytes encrypts one small item the way Seal does on the host, so a tunnel
// cannot read a chat message.
export async function sealBytes(plain, shareKey, item) {
  const key = await crypto.subtle.deriveKey(hkdf("bula-file:" + item), shareKey, { name: "AES-GCM", length: 256 }, false, ["encrypt"]);
  const nonce = crypto.getRandomValues(new Uint8Array(12));
  const aad = new DataView(new ArrayBuffer(8));
  aad.setBigUint64(0, 0n);
  const sealed = new Uint8Array(await crypto.subtle.encrypt({ name: "AES-GCM", iv: nonce, additionalData: aad }, key, plain));
  const out = new Uint8Array(4 + nonce.length + sealed.length + 4);
  new DataView(out.buffer).setUint32(0, nonce.length + sealed.length);
  out.set(nonce, 4);
  out.set(sealed, 4 + nonce.length);
  return out;
}

// openSealed decrypts one item, a file ID or a label, as it arrives. Each frame
// becomes its own Blob so the browser can move a large file out of memory.
export async function openSealed(stream, shareKey, item, onBytes = () => {}) {
  const key = await crypto.subtle.deriveKey(hkdf("bula-file:" + item), shareKey, { name: "AES-GCM", length: 256 }, false, ["decrypt"]);
  const read = exactReader(stream);
  const parts = [];
  for (let counter = 0; ; counter++) {
    const size = new DataView((await read(4)).buffer).getUint32(0);
    if (size === 0) return new Blob(parts, { type: "application/octet-stream" });
    if (size < nonceSize + tagSize || size > maxFrame) throw new Error("bad frame");
    const frame = await read(size);
    const aad = new DataView(new ArrayBuffer(8));
    aad.setBigUint64(0, BigInt(counter));
    const plain = await crypto.subtle.decrypt({
      name: "AES-GCM",
      iv: frame.subarray(0, nonceSize),
      additionalData: aad,
    }, key, frame.subarray(nonceSize));
    parts.push(new Blob([plain]));
    onBytes(plain.byteLength);
  }
}

// exactReader returns a function that reads exactly n bytes. Running out early
// throws, because a stream without its terminator is an incomplete file.
function exactReader(stream) {
  const reader = stream.getReader();
  let pending = new Uint8Array(0);
  return async (n) => {
    const out = new Uint8Array(n);
    let at = 0;
    while (at < n) {
      if (!pending.length) {
        const { done, value } = await reader.read();
        if (done) throw new Error("connection closed early");
        pending = value;
      }
      const take = pending.subarray(0, n - at);
      out.set(take, at);
      at += take.length;
      pending = pending.subarray(take.length);
    }
    return out;
  };
}
