// Compile in front of the loop.
export function f(text: string): string {
  const pattern = /a/gu;
  pattern.compile("", "g");
  let last = "";
  for (let found = pattern.exec(text); found !== null; found = pattern.exec(text)) {
    last = found[0];
  }
  return last;
}
