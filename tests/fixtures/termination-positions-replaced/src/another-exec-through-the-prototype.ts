// Another exec through the prototype.
const prototype = Object.getPrototypeOf(/a/) as RegExp;
prototype.exec = function (): RegExpExecArray | null {
  return [] as unknown as RegExpExecArray;
};
export function f(text: string): string {
  const pattern = /a/gu;
  let last = "";
  for (let found = pattern.exec(text); found !== null; found = pattern.exec(text)) {
    last = found[0];
  }
  return last;
}
