import type { PositiveNumber } from "@easter-proven-ts/types";

interface Sink {
  push(value: number): number;
}

export function stored(prices: PositiveNumber[] | { [position: number]: number }): void {
  prices[0] = 1;
}

export function storedPlain(numbers: number[] | { [position: number]: number }): void {
  numbers[0] = -1;
}

export function pushed(holder: { prices: PositiveNumber[] | Sink }): void {
  holder.prices.push(1);
}

export function storedWrong(prices: PositiveNumber[] | { [position: number]: number }): void {
  prices[0] = -1;
}

export function pushedWrong(holder: { prices: PositiveNumber[] | Sink }): void {
  holder.prices.push(-1);
}
