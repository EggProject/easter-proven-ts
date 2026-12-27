import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: number;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
class Animal {
  price: number = 5;
}
class Dog extends Animal {
  extra: number = 1;
  lower(): void {
    this.price = 0;
  }
}
class Taker {
  take(animal: Animal): void {}
}
class DogTaker extends Taker {
  override take(animal: Dog): void {
    animal.lower();
  }
}
export function use(): PositiveOrZeroNumber {
  const taker: Taker = new DogTaker();
  const animal = new Dog();
  taker.take(animal);
  return animal.price - 5;
}
