class Kind {
  static all: object[] = [];
  static [Symbol.hasInstance](value: unknown): boolean {
    Kind.all.push({});
    return true;
  }
}
export function instanceOf(items: object[]): number {
  let n = 0;
  for (const item of items) {
    if (item instanceof Kind) {
    }
  }
  return n;
}
export const probe = (): number => {
  Kind.all.push({});
  return instanceOf(Kind.all);
};
