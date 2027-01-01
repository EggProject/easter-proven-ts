class Row {
  public toLocaleString(): string {
    return [new Row()].toLocaleString();
  }
}
export function f(): string {
  return [new Row()].toLocaleString();
}
