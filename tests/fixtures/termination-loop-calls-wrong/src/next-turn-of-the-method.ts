const steps: number[] = [0];

const pause = (): Promise<void> =>
  new Promise<void>((resolve: () => void): void => {
    setTimeout(resolve, 1);
  });

class Ticker {
  async tick(): Promise<void> {
    steps.push(1);
    await pause();

    for (let index = 0; index < steps.length; index++) {
      void ticker.tick();
    }
  }
}

const ticker: Ticker = new Ticker();

export const probe = (): void => {
  void ticker.tick();
};
