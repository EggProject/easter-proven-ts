let lastCounter: Counter | undefined = undefined;

// this is an implicit parameter of a method: what the method does with it is
// read from its body.

class Counter {
  count = 0;
  names: string[] = [];

  remember(): void {
    lastCounter = this;
  }

  later(): void {
    setTimeout((): void => {
      this.count = 1;
    }, 0);
  }

  // CP403: this and a part of it are lent to one call that can change them.
  merge(names: string[]): void {
    this.names.splice(0);
    names.splice(0);
  }

  mergeOwnNames(): void {
    this.merge(this.names);
  }

  close(this: Counter): number {
    const count = this.count;
    lastCounter = this;
    return count;
  }
}

// CP401: the receiver is stored where it outlives the call.

export function readAfterRemember(counter: Counter): number {
  counter.remember();
  return counter.count;
}

// CP401: a function that runs later holds the receiver.

export function readAfterLater(counter: Counter): number {
  counter.later();
  return counter.count;
}

// CP401: the same through a declared this parameter.

export function closedTwice(counter: Counter): number {
  counter.close();
  return counter.close();
}
