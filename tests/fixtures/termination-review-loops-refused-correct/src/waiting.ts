export async function fLimitByRoundCorrect(size: number): Promise<void> {
  if (!(size <= 1000)) { return; }
  for (let round = 0; round < 10; round++) {
    const limit = size - round;
    for (let index = 0; index < limit; index++) { await Promise.resolve(); }
  }
}

export async function fLimitFallsCorrect(size: number): Promise<void> {
  if (!(size <= 1000)) { return; }
  let limit = size;
  for (let round = 0; round < 10; round++) {
    for (let index = 0; index < limit; index++) { await Promise.resolve(); }
    limit = limit - 1;
  }
}

export function fWrappedCallbackCorrect(size: number): void {
  if (!(size <= 1000)) { return; }
  let limit = size;
  [1, 2].forEach(((x: number): void => { for (let i = 0; i < limit; i++) { limit = limit - 1; } }) as (x: number) => void);
}
