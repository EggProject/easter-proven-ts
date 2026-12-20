"use strict";
const path = require("node:path");

module.exports = function createTsContractsPlugin(context) {
  return {
    name: "@ts-contracts/plugin",
    source: path.resolve(context.dirname, "go"),
    stage: "transform",
    hostInputHashes: {},
  };
};
