export function run(): string { const link: URL = new URL("http://a/?b=1"); link.searchParams.append("c", "2"); return link.toString() + link.toJSON() + new URLSearchParams("a=1").toString(); }
