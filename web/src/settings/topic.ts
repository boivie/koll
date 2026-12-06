// Helpers for setting up ntfy push notifications.

// The public ntfy server. Anyone who knows a topic's name can read it, so
// a topic there is proposed long and random, like a password.
export const NTFY_SH = 'https://ntfy.sh';

const ALPHABET = 'abcdefghijklmnopqrstuvwxyz0123456789';

// randomTopic proposes a topic name: "koll-" and 24 random letters and
// digits (about 124 bits), well inside ntfy's 64 characters.
export function randomTopic(
  fill: (b: Uint8Array<ArrayBuffer>) => Uint8Array = (b) =>
    crypto.getRandomValues(b)
): string {
  let out = '';
  // 252 is the largest multiple of 36 under 256: bytes above it are
  // skipped so every character is equally likely.
  while (out.length < 24) {
    for (const b of fill(new Uint8Array(32))) {
      if (b < 252 && out.length < 24) out += ALPHABET[b % 36];
    }
  }
  return `koll-${out}`;
}

// topicURL joins a server and a topic name into the URL Koll publishes to.
export function topicURL(server: string, topic: string): string {
  return `${server.trim().replace(/\/+$/, '')}/${topic.trim()}`;
}

// splitTopicURL reads a topic URL back into its server and topic name, as
// the ntfy apps ask for them.
export function splitTopicURL(url: string): { server: string; topic: string } {
  const i = url.lastIndexOf('/');
  if (i < 0) return { server: '', topic: url };
  return { server: url.slice(0, i), topic: url.slice(i + 1) };
}
