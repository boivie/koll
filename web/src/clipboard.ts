// copyText puts text on the clipboard. The clipboard API needs a secure
// page (https or localhost); elsewhere the text is selected and copied the
// old way, in the given box or, with none, in a hidden one made for it.
export async function copyText(text: string, input: HTMLInputElement | null) {
  try {
    await navigator.clipboard.writeText(text);
    return true;
  } catch {
    if (input) {
      input.select();
      return document.execCommand('copy');
    }
    const had = document.activeElement;
    const box = document.createElement('textarea');
    box.value = text;
    box.setAttribute('readonly', '');
    box.style.position = 'fixed';
    box.style.opacity = '0';
    document.body.appendChild(box);
    box.select();
    const ok = document.execCommand('copy');
    box.remove();
    if (had instanceof HTMLElement) had.focus({ preventScroll: true });
    return ok;
  }
}
