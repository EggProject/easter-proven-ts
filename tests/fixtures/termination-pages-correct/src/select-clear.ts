export function clear(select: HTMLSelectElement): void {
  while (select.options.length > 0) {
    select.remove(0);
  }
}
