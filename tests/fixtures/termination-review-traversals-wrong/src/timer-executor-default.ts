export async function poll(): Promise<void> {
  await new Promise<void>(
    (resolve: () => void, reject: () => void, early: void = resolve()): void => {
      setTimeout(resolve, 1);
    },
  );
  void poll();
}
