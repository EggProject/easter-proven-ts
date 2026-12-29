const once: RegExpExecArray = /a/u.exec("a") ?? ([""] as unknown as RegExpExecArray);
class Again extends RegExp {
  public override exec(text: string): RegExpExecArray | null {
    return once;
  }
}
export function run(): number {
  let last = 0;
  for (const found of "a".matchAll(new Again("a", "g"))) {
    last = found.index;
  }
  return last;
}
