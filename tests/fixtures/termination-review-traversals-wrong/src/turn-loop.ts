const sleep = (ms: number): Promise<void> =>
  new Promise((resolve: () => void): void => {
    setTimeout(resolve, ms);
  });

export async function poll(): Promise<void> {
  await undefined;
  for (const ms of [] as number[]) {
    await sleep(ms);
  }
  void poll();
}
