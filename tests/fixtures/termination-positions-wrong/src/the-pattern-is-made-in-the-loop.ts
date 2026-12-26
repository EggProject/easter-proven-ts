// The pattern is made in the loop.
export function f(text: string): string {
  let last = "";
  let found: RegExpExecArray | null = null;
  do {
    const pattern = /[a-z]+/gu;
    found = pattern.exec(text);
    last = "a";
  } while (found !== null);
  return last;
}
