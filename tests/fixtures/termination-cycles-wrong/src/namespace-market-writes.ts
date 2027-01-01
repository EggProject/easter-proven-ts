// As CommonJS, a module is an object, and this write puts another one in the place of the module behind it.
import * as market from "./namespace-market";
import { ShopRing, shopDepth, writtenItem } from "./namespace-shop";

(market as { moved: unknown }).moved = { ShopPlain: ShopRing, shopDepth, writtenItem };
