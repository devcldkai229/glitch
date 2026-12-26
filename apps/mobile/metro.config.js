// Expo's default config already handles the pnpm monorepo (watch folders and
// node_modules lookup from the workspace root, symlinks). Kept explicit so
// Metro stays on 8082: Identity owns 8081 on the dev machine.
const { getDefaultConfig } = require("expo/metro-config");

module.exports = getDefaultConfig(__dirname);
