const sleep = (ms: number): Promise<void> =>
  new Promise((resolve: () => void): void => {
    setTimeout(resolve, ms);
  });
async function maybe(isOn: boolean): Promise<void> {
  isOn ? await sleep(1) : await sleep(2);
}
export async function poll(): Promise<void> {
  await maybe(false);
  void poll();
}
