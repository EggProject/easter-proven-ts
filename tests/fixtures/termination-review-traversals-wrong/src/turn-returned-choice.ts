const sleep = (ms: number): Promise<void> =>
  new Promise((resolve: () => void): void => {
    setTimeout(resolve, ms);
  });
function either(isOn: boolean): Promise<void> {
  return isOn ? sleep(1) : Promise.resolve();
}
export async function poll(): Promise<void> {
  await either(false);
  void poll();
}
