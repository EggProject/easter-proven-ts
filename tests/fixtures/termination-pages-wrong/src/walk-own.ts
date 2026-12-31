class Loop extends HTMLElement {
  override get firstElementChild(): Element | null {
    return this;
  }
}
customElements.define("x-loop", Loop);
export function walk(node: Element): void {
  const first = node.firstElementChild;
  if (first !== null) {
    walk(first);
  }
}
export function start(): void {
  walk(new Loop());
}
