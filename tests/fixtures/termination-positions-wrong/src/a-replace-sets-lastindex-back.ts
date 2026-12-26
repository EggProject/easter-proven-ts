// A replace sets lastIndex back.
export function f(text: string): string {
  const pattern = /[a-z]+/gu;
  let last = "";
  for (let found = pattern.exec(text); found !== null; found = pattern.exec(text)) {
    last = text.replace(pattern, "");
  }
  return last;
}
