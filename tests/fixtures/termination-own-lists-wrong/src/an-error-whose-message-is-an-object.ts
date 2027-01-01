// An error whose message is an object.
const kept: number[] = [1];
class Failure extends Error {
  public constructor(text: { toString(): string }) {
    super(text as string);
  }
}
function read(all: readonly number[], text: { toString(): string }): void {
  const lines: Error[] = [];
  for (let index = 0; index < all.length; index++) {
    lines.push(new Failure(text));
  }
}
export function f(): void {
  read(kept, {
    toString(): string {
      kept.push(1);
      return "";
    },
  });
}
