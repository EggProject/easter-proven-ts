import type { PositiveOrZeroInteger } from "@easter-proven-ts/types";
export class Stack {
  private items: number[] = [];
  readonly #kept: number[] = [1];
  private readonly names: readonly string[];
  public constructor(names: readonly string[] = ["a"]) { this.names = names; }
  public get size(): PositiveOrZeroInteger { return this.items.length; }
  public get kept(): PositiveOrZeroInteger { return this.#kept.length; }
  public get count(): PositiveOrZeroInteger { return this.names.length; }
  public keep(): void { this.items = this.items.filter((item: number): boolean => item > 1); }
}
export default { Stack };
