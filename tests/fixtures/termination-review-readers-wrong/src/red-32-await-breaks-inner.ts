async function f(items: number[], wait: () => Promise<void>): Promise<void> {
  for (const item of items) {
    for (const other of [1, 2]) {
      await wait();
      break;
    }
  }
}
const all = [1];
const add = (): void => {
  all.push(1);
  setTimeout(add);
};
add();
void f(
  all,
  (): Promise<void> =>
    new Promise((resolve: () => void): void => {
      setTimeout(resolve);
    }),
);

export {};
