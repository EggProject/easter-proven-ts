async function f(items: number[], wait: () => Promise<boolean>): Promise<void> {
  for (const item of items) {
    if (await wait()) {
      continue;
    }
    break;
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
  (): Promise<boolean> =>
    new Promise((resolve: (value: boolean) => void): void => {
      setTimeout((): void => {
        resolve(true);
      });
    }),
);

export {};
