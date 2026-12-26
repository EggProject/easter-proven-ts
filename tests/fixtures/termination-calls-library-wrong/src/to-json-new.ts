class Row {
  public toJSON(): object {
    return { row: new Row() };
  }
}
export function f(): string {
  return JSON.stringify(new Row());
}
