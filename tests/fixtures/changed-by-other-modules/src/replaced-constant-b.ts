import * as market from "./replaced-constant";
(market as { lowest: number }).lowest = -1;
(market as { most: number }).most = Infinity;
(market as { unit: string }).unit = "a";
