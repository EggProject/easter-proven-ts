// IndexOf without moving on.
export function f(text: string): number {
  let count = 0;
  let position = text.indexOf(" ");
  while (position !== -1) {
    count = 1;
    position = text.indexOf(" ", position);
  }
  return count;
}
