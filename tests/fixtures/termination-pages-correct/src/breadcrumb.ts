export function path(node: Element): string {
  let text = "";
  let current: Element | null = node;
  while (current !== null) {
    text = `${current.tagName} ${text}`;
    current = current.parentElement;
  }
  return text;
}
