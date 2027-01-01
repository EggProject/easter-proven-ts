class Keeper {
  static held: number[] | null = null;
  static [Symbol.hasInstance](value: unknown): boolean {
    Keeper.held = value as number[];
    return false;
  }
}
function f(visit: () => void): void {
  const values: number[] = [1];
  if ((values as unknown) instanceof Keeper) {
    return;
  }
  for (const value of values) {
    visit();
  }
}
f((): void => {
  if (Keeper.held !== null) {
    Keeper.held.push(1);
  }
});

export {};
