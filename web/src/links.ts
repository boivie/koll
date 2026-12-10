// Links in values people and agents write: a field or Decision holds plain
// text, and a URL in it should open with a click.

// A key ending in _url holds one link; the server refuses anything else.
export const isLinkKey = (key: string) => key.endsWith('_url');

export type Part = { text: string } | { url: string };

// linkParts splits text into plain runs and http(s) URLs. Punctuation that
// ends a sentence is left out of a URL, and so is a closing parenthesis
// that does not close one opened inside it.
export function linkParts(text: string): Part[] {
  const parts: Part[] = [];
  let last = 0;
  for (const m of text.matchAll(/https?:\/\/[^\s<>"']+/g)) {
    let url = m[0].replace(/[.,;:!?]+$/, '');
    while (url.endsWith(')') && url.split(')').length > url.split('(').length) {
      url = url.slice(0, -1).replace(/[.,;:!?]+$/, '');
    }
    if (!URL.canParse(url) || !new URL(url).hostname) continue;
    if (m.index > last) parts.push({ text: text.slice(last, m.index) });
    parts.push({ url });
    last = m.index + url.length;
  }
  if (last < text.length) parts.push({ text: text.slice(last) });
  return parts;
}

// shortUrl is a URL as a person reads it: without the scheme, a leading
// www. or a trailing slash.
export function shortUrl(url: string): string {
  return url
    .replace(/^https?:\/\//, '')
    .replace(/^www\./, '')
    .replace(/\/$/, '');
}
