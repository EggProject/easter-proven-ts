import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Coin {
  worth: PositiveOrZeroNumber;
}
interface ShownCoin {
  readonly worth: PositiveOrZeroNumber;
}
const purse: ShownCoin[] = [];
export function keep(coin: ShownCoin): void {
  purse.push(coin);
}
export function lower(coin: { worth: number }): void {
  coin.worth = -1;
}
export function firstWorth(): number {
  return purse[0]?.worth ?? 0;
}
export function keptWrong(): void {
  const coin: Coin = { worth: 1 };
  keep(coin);
  lower(coin);
}
export async function awaitedWrong(
  run: (coin: ShownCoin) => void,
): Promise<void> {
  const coin: Coin = { worth: 1 };
  await run(coin);
  lower(coin);
}
export function kept(): void {
  const coin: Coin = { worth: 1 };
  keep(coin);
  coin.worth = 2;
}
