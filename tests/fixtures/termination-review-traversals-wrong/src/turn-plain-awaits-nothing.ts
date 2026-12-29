const sleep = (ms: number): Promise<void> =>
  new Promise((resolve: () => void): void => {
    setTimeout(resolve, ms);
  });
function start(): Promise<void> {
  void sleep(1);
  return Promise.resolve();
}
export async function poll(): Promise<void> {
  await start();
  void poll();
}
