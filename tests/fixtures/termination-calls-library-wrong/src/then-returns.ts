class Row {
  public then<First, Second>(done?: ((value: number) => First | PromiseLike<First>) | null): PromiseLike<First | Second> {
    void done;
    return Promise.resolve(new Row()) as unknown as PromiseLike<First | Second>;
  }
}
export async function f(): Promise<void> {
  await Promise.resolve(new Row());
}
