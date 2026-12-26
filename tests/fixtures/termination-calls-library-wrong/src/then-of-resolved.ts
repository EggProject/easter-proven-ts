class Row {
  public then(done: (value: number) => void): void {
    void done;
    void Promise.resolve(new Row());
  }
}
export async function f(): Promise<void> {
  await Promise.resolve(new Row());
}
