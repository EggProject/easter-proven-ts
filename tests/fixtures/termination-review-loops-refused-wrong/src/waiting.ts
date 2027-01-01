interface BoxFieldAsLimitWrong { limit: number }
async function waitFieldAsLimitWrong(box: BoxFieldAsLimitWrong): Promise<void> { await Promise.resolve(); box.limit = box.limit + 1; }
export async function fFieldAsLimitWrong(box: BoxFieldAsLimitWrong): Promise<void> {
  if (!(box.limit <= 1000)) { return; }
  for (let round = 0; round < 10; round++) {
    for (let index = 0; index < box.limit; index++) { await waitFieldAsLimitWrong(box); }
  }
}
export async function gFieldAsLimitWrong(limit: number): Promise<void> { await fFieldAsLimitWrong({ limit }); }

export async function fIndexStandsWrong(size: number): Promise<void> {
  if (!(size <= 1000)) { return; }
  let limit = size;
  for (let round = 0; round < 10; round++) {
    for (let index = 0; index < limit; index += 0) { await Promise.resolve(); }
    limit = limit - 1;
  }
}

export async function fLimitRisesWhileWaitingWrong(size: number): Promise<void> {
  if (!(size <= 1000)) { return; }
  let limit = size;
  const more = (): void => { limit = limit + 1; };
  for (let round = 0; round < 10; round++) {
    for (let index = 0; index < limit; index++) { await Promise.resolve().then(more); }
    limit = limit - 1;
  }
}

export async function fLimitRisesWrong(size: number): Promise<void> {
  if (!(size <= 1000)) { return; }
  let limit = size;
  for (let round = 0; round < 10; round++) {
    for (let index = 0; index < limit; index++) { await Promise.resolve(); limit = limit + 1; }
    limit = limit - 1;
  }
}

export function fWrappedCallbackWrong(size: number): void {
  if (!(size <= 1000)) { return; }
  let limit = size;
  [1].forEach(((x: number): void => { for (let i = 0; i < limit; i++) { limit = limit + 1; } }) satisfies (x: number) => void);
}
