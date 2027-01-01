// A hexadecimal escape with a question mark.
export function f(text: string): string {
  const pattern = /\x61?/g;
  let last = "";
  for (let found = pattern.exec(text); found !== null; found = pattern.exec(text)) {
    last = found[0];
  }
  return last;
}
