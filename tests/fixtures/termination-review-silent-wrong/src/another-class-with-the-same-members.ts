// The file place-of-the-resolved-member.ts has classes with the same members. Its messages name those and not the ones here.
export class OtherKeeper {
  readonly all: number[][] = [];
  store(value: number[]): void {
    this.all.push(value);
  }
  set last(value: number[]) {
    this.all.push(value);
  }
}
