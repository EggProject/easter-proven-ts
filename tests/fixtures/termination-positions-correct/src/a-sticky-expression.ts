// A sticky expression.
export function f(text: string): string {
  const pattern = /\s*(?:\d+|[a-z])/uy;
  let last = "";
  let found = pattern.exec(text);
  while (found !== null) {
    last = found[0];
    found = pattern.exec(text);
  }
  return last;
}
