let held: number[] = [];
function f(visit: () => void): void {
  const values: number[] = [1];
  held = held.length > 5 ? held : values;
  for (const value of values) {
    visit();
  }
}
f((): void => {
  held.push(1);
});

export {};
