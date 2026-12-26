// Zero times.
export function f(text: string): string {
  const pattern = /(?:ab){0,3}/gu;
  let last = "";
  for (let found = pattern.exec(text); found !== null; found = pattern.exec(text)) {
    last = found[0];
  }
  return last;
}
