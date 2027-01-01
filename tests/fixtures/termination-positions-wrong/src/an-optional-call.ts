// An optional call.
export function f(text: string | undefined): number {
  let position: number | undefined = 0;
  let count = 0;
  while (position !== -1) {
    count = 1;
    position = text?.indexOf(" ", (position ?? 0) + 1);
  }
  return count;
}
