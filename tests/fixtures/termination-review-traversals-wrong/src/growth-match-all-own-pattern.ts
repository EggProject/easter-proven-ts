class Again extends RegExp {
  public override exec(text: string): RegExpExecArray | null {
    this.lastIndex = 0;
    return super.exec(text);
  }
}
export function run(): number {
  let last = 0;
  for (const found of "a".matchAll(new Again("a", "g"))) {
    last = found.index;
  }
  return last;
}
