enum Tier {
  Basic = 1,
  Premium = 2,
}

export function label(tier: Tier): string {
  return tier === Tier.Basic || tier === Tier.Premium ? "known" : "impossible";
}
