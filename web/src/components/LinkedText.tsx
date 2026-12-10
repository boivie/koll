import { linkParts, shortUrl } from '../links';

// Plain text with every http(s) URL in it as a link, shown short (its full
// address in the tooltip). Links leave the app in a new tab; a click on one
// is not also a click on the row around it.
export function LinkedText({ text }: { text: string }) {
  return linkParts(text).map((p, i) =>
    'url' in p ? (
      <a
        key={i}
        href={p.url}
        title={p.url}
        target="_blank"
        rel="noopener noreferrer nofollow"
        onClick={(e) => e.stopPropagation()}
        className="break-all text-primary underline underline-offset-2"
      >
        {shortUrl(p.url)}
      </a>
    ) : (
      <span key={i}>{p.text}</span>
    )
  );
}
