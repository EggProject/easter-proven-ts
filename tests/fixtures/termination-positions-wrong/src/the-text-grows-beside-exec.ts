// The text grows beside exec.
export function f(start: string): string {
  let text = start;
  const pattern = /[a-z]+/gu;
  for (let found = pattern.exec(text); found !== null; found = pattern.exec(text)) {
    text += " a";
  }
  return text;
}
