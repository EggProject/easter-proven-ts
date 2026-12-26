// The literal stands in the condition.
export function f(text: string): string {
  let last = "";
  let found: RegExpExecArray | null = null;
  while ((found = /[a-z]+/gu.exec(text)) !== null) {
    last = found[0];
  }
  return last;
}
