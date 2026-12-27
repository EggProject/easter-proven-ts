// A method puts what it reads into a field of its object, which every other code can name.
interface Entry {
  readonly name: string;
}

export class Open {
  public readonly all: Entry[] = [];

  public addAll(list: readonly Entry[]): void {
    for (const entry of list) {
      this.all.push(entry);
    }
  }
}

export class Closed {
  private readonly all: Entry[] = [];

  public addAll(list: readonly Entry[]): void {
    for (const entry of list) {
      this.all.push(entry);
    }
  }

  public count(): number {
    return this.all.length;
  }
}

export class Words {
  public readonly known: Set<string> = new Set();
  public readonly inOrder: string[] = [];

  public learn(items: readonly { readonly tags: ReadonlySet<string> }[]): void {
    for (const item of items) {
      for (const tag of item.tags) {
        this.known.add(tag);
        this.inOrder.push(tag);
      }
    }
  }
}

export function use(): number {
  const open = new Open();
  const closed = new Closed();
  open.addAll([{ name: "a" }]);
  closed.addAll([{ name: "b" }]);
  return closed.count();
}
