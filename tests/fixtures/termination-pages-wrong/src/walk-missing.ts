export function walk(node: Element | null): void {
  walk(node?.firstElementChild ?? null);
}
