export class Replaced {
  public sum: number = 0;
  public add(value: number): void { this.sum = value; }
  public replace(add: (value: number) => void): void { this.add = add; }
  public addAll(values: readonly number[]): void { for (const value of values) { this.add(value); } }
}
