// runForever of the library runs: it awaits a round and begins the next one, and an error of a round is the only way out.
import { runForever } from "@easter-proven-ts/types";

let failing: number = 0;
let throwing: number = 0;

const pause = async (): Promise<void> => {
  await new Promise<void>((resolve: () => void): void => {
    setTimeout(resolve, 1);
  });
};

export async function failInTheThirdRound(): Promise<void> {
  await runForever(async (): Promise<void> => {
    failing += 1;
    await pause();
    if (failing === 3) {
      throw new RangeError("the third round failed");
    }
  });
}

export function failedRounds(): number {
  return failing;
}

// This round is not asynchronous, so it throws before runForever has a promise to await.
export async function throwAtOnce(): Promise<void> {
  await runForever((): Promise<void> => {
    throwing += 1;
    throw new TypeError("no promise at all");
  });
}

export function thrownRounds(): number {
  return throwing;
}
