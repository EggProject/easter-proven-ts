export function f(select: HTMLSelectElement): string[] {
  const all: string[] = [];
  for (const option of select.options) {
    all.push(option.value);
  }
  return all;
}
