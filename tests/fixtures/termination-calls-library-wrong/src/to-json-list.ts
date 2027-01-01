class Row {
  public readonly name: string = "a";
  public toJSON(): readonly Row[] {
    return [new Row()];
  }
}
export function f(): string {
  return JSON.stringify(new Row());
}
