// A function in front of the condition writes the position later.
export function f(text: string): number {
  let count = 0;
  for (
    let position = text.indexOf(" "),
      back = (): void => {
        position = 0;
      };
    position !== -1;
    position = text.indexOf(" ", position + 1)
  ) {
    back();
    count = 1;
  }
  return count;
}
