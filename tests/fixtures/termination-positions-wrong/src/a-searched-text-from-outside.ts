// A searched text from outside.
export function f(text: string, search: string): number {
  let count = 0;
  let position = text.indexOf(search);
  while (position !== -1) {
    count = 1;
    position = text.indexOf(search, position + 1);
  }
  return count;
}
