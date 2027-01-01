const sleep = (ms: number): Promise<void> =>
  new Promise((resolve: () => void): void => {
    setTimeout(resolve, ms);
  });

export async function poll(): Promise<void> {
  const done = await sleep(1);
  void poll();
}
