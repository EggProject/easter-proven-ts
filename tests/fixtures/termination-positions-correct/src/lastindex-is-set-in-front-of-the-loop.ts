// LastIndex is set in front of the loop.
export function f(text: string): number {
  const pattern = /\d+/y;
  pattern.lastIndex = 3;
  let count = 0;
  let found: RegExpExecArray | null = pattern.exec(text);
  while (found != null && count < 10) {
    count += 1;
    found = pattern.exec(text);
  }
  return count;
}
