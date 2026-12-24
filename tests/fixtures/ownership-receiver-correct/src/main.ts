// A method may read and change this, and return it: the caller then holds the
// object under both names.

class Counter {
  count = 0;

  increment(): number {
    this.count = this.count + 1;
    return this.count;
  }

  close(this: Counter): Counter {
    return this;
  }
}

export function counted(): number {
  const counter = new Counter();
  counter.increment();
  const closed = counter.close();
  return closed.count;
}
