const sleep = (ms: number): Promise<void> =>
  new Promise((resolve: () => void): void => {
    setTimeout(resolve, ms);
  });

export async function poll(): Promise<void> {
  await new Promise<void>((resolve: () => void, reject: () => void, wait: number = 1): void => {
    setTimeout(resolve, wait);
  });
  void poll();
}
