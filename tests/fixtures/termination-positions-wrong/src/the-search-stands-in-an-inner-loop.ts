// The search stands in an inner loop.
export function f(text: string): number {
  let count = 0;
  let position = text.indexOf(" ");
  while (position !== -1) {
    for (let index = 0; index < 2; index++) {
      position = text.indexOf(" ", position + 1);
    }
    count = 1;
  }
  return count;
}
