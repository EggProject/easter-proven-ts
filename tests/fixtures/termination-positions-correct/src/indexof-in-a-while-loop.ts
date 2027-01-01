// IndexOf in a while loop.
export function f(text: string): number {
  let count = 0;
  let position = text.indexOf(" ");
  while (position !== -1) {
    count = 1;
    position = text.indexOf(" ", position + 1);
  }
  return count;
}
