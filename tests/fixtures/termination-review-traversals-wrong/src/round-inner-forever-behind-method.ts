import { runForever } from "@easter-proven-ts/types";
const sleep = (ms: number): Promise<void> =>
  new Promise((resolve: () => void): void => {
    setTimeout(resolve, ms);
  });
export class Server {
  private async serve(): Promise<void> {
    await runForever(async (): Promise<void> => {
      await sleep(1);
    });
  }
  public async run(): Promise<void> {
    await runForever(async (): Promise<void> => {
      await this.serve();
      console.log("SECOND PART REACHED");
    });
  }
}
