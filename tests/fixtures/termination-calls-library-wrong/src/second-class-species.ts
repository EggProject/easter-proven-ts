class Middle extends Array<number> {}
class Stack extends Middle {
  constructor() {
    super();
    this.map((value: number): number => value);
  }
}
export function f(): Stack {
  return new Stack();
}
