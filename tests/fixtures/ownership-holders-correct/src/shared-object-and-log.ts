import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
declare function report(given: unknown): void;
declare const response: Response;
class Clock {
  now(): number {
    return Date.now();
  }
}
class First {
  private readonly clock: Clock;
  constructor(clock: Clock) {
    this.clock = clock;
  }
  time(): number {
    return this.clock.now();
  }
}
class Second {
  private readonly clock: Clock;
  constructor(clock: Clock) {
    this.clock = clock;
  }
  time(): number {
    return this.clock.now();
  }
}
export async function times(): Promise<number> {
  const clock = new Clock();
  const first = new First(clock);
  const second = new Second(clock);
  try {
    const body: unknown = await response.json();
    report(body);
  } catch (error) {
    report(error);
  }
  return first.time() + second.time();
}
