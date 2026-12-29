const sleep = (ms: number): Promise<void> =>
  new Promise((resolve: () => void): void => {
    setTimeout(resolve, ms);
  });
async function one(count: 0 | 1): Promise<void> {
  if (count === 0) {
    await two();
  }
}
async function two(): Promise<void> {
  await one(1);
}
export async function poll(): Promise<void> {
  await one(0);
  void poll();
}
