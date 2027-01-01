class Slow<Value> extends Promise<Value> {
  static override resolve<Value>(value?: Value): Promise<Value> {
    void Slow.all([1]);
    return super.resolve(value as Value);
  }
}
export function f(): void {
  void Slow.all([1]);
}
