const sleep = (ms: number): Promise<void> =>
  new Promise((resolve: () => void): void => {
    setTimeout(resolve, ms);
  });

export async function poll(): Promise<void> {
  await undefined;
  (1 as number) === 2 && (await sleep(1));
  void poll();
}
