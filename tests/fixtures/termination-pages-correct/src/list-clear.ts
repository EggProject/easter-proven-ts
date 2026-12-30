export function clear(list: Element): void {
  while (list.firstChild) {
    list.removeChild(list.firstChild);
  }
}
