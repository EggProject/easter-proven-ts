// Undefined is no answer of exec.
export function f(text: string): string {
  const pattern = /a/gu;
  let last = "";
  let found: RegExpExecArray | null | undefined = pattern.exec(text);
  while (found !== undefined) {
    last = "b";
    found = pattern.exec(text);
  }
  return last;
}
