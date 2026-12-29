const sleep = (ms: number): Promise<void> =>
  new Promise((resolve: () => void): void => {
    setTimeout(resolve, ms);
  });

export async function poll(): Promise<void> {
  await undefined;
  switch (Number("1")) {
    case 2:
      await sleep(1);
  }
  void poll();
}
