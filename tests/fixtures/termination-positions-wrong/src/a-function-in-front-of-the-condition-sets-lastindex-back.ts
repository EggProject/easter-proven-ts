// A function in front of the condition sets lastIndex back.
export function f(text: string): number {
  let count = 0;
  for (
    let pattern = /a/gu,
      found = pattern.exec(text),
      back = (): void => {
        pattern.lastIndex = 0;
      };
    found !== null;
    found = pattern.exec(text)
  ) {
    back();
    count = 1;
  }
  return count;
}
