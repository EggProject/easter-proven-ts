class Row {
  public then(done: (value: number) => void): void {
    void done;
    void Promise.all([new Row()]);
  }
}
export async function f(): Promise<void> {
  await Promise.all([new Row()]);
}
