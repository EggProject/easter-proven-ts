export function reverse(list: Element): void {
  for (const child of [...list.children].reverse()) {
    list.append(child);
  }
}
