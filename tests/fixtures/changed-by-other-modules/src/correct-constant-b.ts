import * as market from "./correct-constant";
export const copy: number = market.lowest;
export const size: number = market.unit.length;
export const double: number = market.twice();
export const isSame: boolean = (market as { readonly lowest: number }).lowest === copy;
