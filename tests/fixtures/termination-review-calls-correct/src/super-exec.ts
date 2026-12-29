class Quiet extends RegExp {
  override exec(text: string): RegExpExecArray | null {
    return super.exec(text);
  }
}
export function found(): boolean {
  return new Quiet("a", "u").test("a");
}
