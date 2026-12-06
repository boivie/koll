import Md from 'react-markdown';
import remarkGfm from 'remark-gfm';
import rehypeSanitize from 'rehype-sanitize';

// Markdown written by members and agents. Raw HTML in it is never rendered
// (react-markdown shows it as text), and the sanitizer strips anything the
// markdown itself could smuggle in, such as javascript: links. Links leave
// the app in a new tab.
export function Markdown({
  children,
  className = '',
}: {
  children: string;
  className?: string;
}) {
  return (
    <div className={`md ${className}`}>
      <Md
        remarkPlugins={[remarkGfm]}
        rehypePlugins={[rehypeSanitize]}
        components={{
          a: ({ href, children }) => (
            <a href={href} target="_blank" rel="noopener noreferrer nofollow">
              {children}
            </a>
          ),
        }}
      >
        {children}
      </Md>
    </div>
  );
}
