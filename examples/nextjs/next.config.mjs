import withTtsc from "@ttsc/unplugin/next";

/** @type {import("next").NextConfig} */
const nextConfig = {
  reactStrictMode: true,
  // Next.js adds its editor plugin entry ({ "name": "next" }) to the tsconfig
  // it uses; ttsc rejects plugin entries without "transform". Next therefore
  // gets its own tsconfig, and ttsc keeps tsconfig.json.
  typescript: { tsconfigPath: "tsconfig.next.json" },
};

// withTtsc runs @ts-contracts/plugin on every TypeScript module, for both
// Turbopack (the default) and webpack.
export default withTtsc(nextConfig);
