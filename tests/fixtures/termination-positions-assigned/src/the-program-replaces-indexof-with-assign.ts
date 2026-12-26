// The program replaces indexOf with assign.
Object.assign(String.prototype, {
  indexOf(): number {
    return 1;
  },
});
export function f(text: string): number {
  let count = 0;
  let position = text.indexOf(" ");
  while (position !== -1) {
    count = 1;
    position = text.indexOf(" ", position + 1);
  }
  return count;
}
