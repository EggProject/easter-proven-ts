// No global flag.
export function f(text: string): string {
  const pattern = /[a-z]+/u;
  let last = "";
  for (let found = pattern.exec(text); found !== null; found = pattern.exec(text)) {
    last = found[0];
  }
  return last;
}
