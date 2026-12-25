import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Methods {
  readonly lowered: () => number;
}
interface State {
  readonly price: PositiveOrZeroNumber;
}
export const methods: Methods & ThisType<State> = {
  lowered(): number {
    return this.price;
  },
};
