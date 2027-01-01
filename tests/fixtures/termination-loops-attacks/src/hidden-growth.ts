// Each loop reads the length of a list that other code makes longer in every round.
// What the loop writes or calls does not show this by its type.

function readBound(from: readonly number[], pushes: number[]["push"]): number {
  let last = 0;
  for (const value of from) {
    last = value;
    pushes(last);
  }
  return last;
}

export function boundParameter(): number {
  const list = [1];
  return readBound(list, list.push.bind(list));
}

const boundList: number[] = [1];
const adds = boundList.push.bind(boundList);

export function boundConstant(from: readonly number[]): void {
  for (const value of from) {
    adds(value);
  }
}

export function boundLocal(): void {
  const list = [1];
  const own = list.push.bind(list);
  for (let index = 0; index < list.length; index++) {
    own(index);
  }
}

export function boundElement(from: readonly number[]): void {
  const all = [boundList.push.bind(boundList)];
  for (const value of from) {
    all[0]?.(value);
  }
}

export function platformType(from: readonly number[], run: VoidFunction): void {
  for (let index = 0; index < from.length; index++) {
    run();
  }
}

export function narrowPush(from: readonly number[], to: { push(value: number): unknown }): void {
  for (const value of from) {
    to.push(value);
  }
}

export function pickedPush(from: readonly number[], to: Pick<number[], "push">): void {
  for (const value of from) {
    to.push(value);
  }
}

export function onlyLength(from: readonly number[], to: { length: number }): void {
  for (let index = 0; index < from.length; index++) {
    to.length = from.length + 1;
  }
}

interface Growing extends Array<number> {
  grow: number[]["push"];
}

export function ownMember(from: readonly number[], to: Growing): void {
  for (const value of from) {
    to.grow(value);
  }
}

class Bag {
  public add(value: number): void {
    if (value < 0) {
      throw new RangeError("negative");
    }
  }
}

export function sameShape(bag: Bag): void {
  for (let index = 0; index < boundList.length; index++) {
    bag.add(index);
  }
}

export function livePage(): void {
  const found = document.getElementsByTagName("p");
  for (let index = 0; index < found.length; index++) {
    document.body.innerHTML += "<p></p>";
  }
}

const splitter = {
  [Symbol.split](): string[] {
    boundList.push(1);
    return [];
  },
};

export function splits(text: string): void {
  for (let index = 0; index < boundList.length; index++) {
    text.split(splitter);
  }
}
