const sleep = (ms: number): Promise<void> =>
  new Promise((resolve: () => void): void => {
    setTimeout(resolve, ms);
  });

export async function poll(): Promise<void> {
  if (Number("1") === 1) {
    await sleep(1);
  } else {
    await sleep(2);
  }
  void poll();
}
