class Stack extends Array<number> {
  constructor() {
    super();
    Stack.from([1]);
  }
}
export function f(): Stack {
  return new Stack();
}
