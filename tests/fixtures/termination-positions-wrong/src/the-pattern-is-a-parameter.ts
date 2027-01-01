// The pattern is a parameter.
export function f(text: string, pattern: RegExp): string {
  let last = "";
  for (let found = pattern.exec(text); found !== null; found = pattern.exec(text)) {
    last = found[0];
  }
  return last;
}
