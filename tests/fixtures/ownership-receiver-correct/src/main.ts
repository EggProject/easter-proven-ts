import type { Owned } from "@easter-proven-ts/types";

// A method may read and change its borrowed this; a this parameter declared
// Owned takes ownership, so the method may return it.

class Counter {
  count = 0;

  increment(): number {
    this.count = this.count + 1;
    return this.count;
  }

  close(this: Owned<Counter>): Counter {
    return this;
  }
}

export function counted(): number {
  const counter = new Counter();
  counter.increment();
  const closed = counter.close();
  return closed.count;
}
