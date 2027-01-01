export function move(from: Element, to: Element): void {
  while (from.firstChild) {
    to.appendChild(from.firstChild);
  }
}
