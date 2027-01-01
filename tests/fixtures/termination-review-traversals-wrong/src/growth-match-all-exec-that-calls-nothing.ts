class Again extends RegExp {
  public override exec(text: string): RegExpExecArray | null {
    const found: RegExpExecArray = Object.assign([text], {
      index: 0,
      input: text,
      groups: undefined,
    }) as unknown as RegExpExecArray;
    return found;
  }
}
export function run(): number {
  let last = 0;
  for (const found of "a".matchAll(new Again("a", "g"))) {
    last = found.index;
  }
  return last;
}
