// Exec in the condition.
export function f(text: string): string {
  const pattern = /(?<name>\w+)=\d*/gu;
  let last = "";
  let found: RegExpExecArray | null = null;
  while ((found = pattern.exec(text)) !== null) {
    last = found[0];
  }
  return last;
}
