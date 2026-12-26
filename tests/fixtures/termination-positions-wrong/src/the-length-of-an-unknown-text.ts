// The length of an unknown text.
export function f(text: string, search: string): number {
  let count = 0;
  let position = text.indexOf(" ");
  while (position !== -1) {
    count = 1;
    position = text.indexOf(" ", position + search.length);
  }
  return count;
}
