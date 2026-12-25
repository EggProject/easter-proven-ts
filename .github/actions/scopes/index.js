const [, claims] = process.env.ACTIONS_RUNTIME_TOKEN.split(".");
console.log(`cache scopes: ${JSON.parse(Buffer.from(claims, "base64url").toString("utf8")).ac}`);
