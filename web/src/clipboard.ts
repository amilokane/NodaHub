export async function copyText(value: string): Promise<boolean> {
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(value);
      return true;
    }
  } catch {
    // Browser permissions may still allow copying the current selection.
  }
  const active = document.activeElement;
  const field =
    active instanceof HTMLInputElement || active instanceof HTMLTextAreaElement
      ? active
      : null;
  const start = field?.selectionStart;
  const end = field?.selectionEnd;
  const direction = field?.selectionDirection;
  const selection = window.getSelection();
  const ranges = Array.from({ length: selection?.rangeCount ?? 0 }, (_, i) =>
    selection?.getRangeAt(i).cloneRange(),
  );
  const text = document.createElement("textarea");
  text.value = value;
  text.readOnly = true;
  text.style.cssText = "position:fixed;left:-9999px;top:0;opacity:0";
  try {
    (active?.closest("dialog[open]") ?? document.body).append(text);
    text.select();
    return document.execCommand("copy");
  } catch {
    return false;
  } finally {
    text.remove();
    if (active instanceof HTMLElement) active.focus({ preventScroll: true });
    selection?.removeAllRanges();
    for (const range of ranges) if (range) selection?.addRange(range);
    if (start != null && end != null)
      field?.setSelectionRange(start, end, direction ?? undefined);
  }
}
