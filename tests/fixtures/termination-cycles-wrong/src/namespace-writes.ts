// As CommonJS, a module is an object, and these writes give two of its members a value that holds itself.
import * as market from "./namespace-shop";

(market as { WrittenItem: unknown }).WrittenItem = market.ShopRing;
(market as { writtenItem: market.ShopPart }).writtenItem = new market.ShopRing();
