import { definePackageConfig } from "../../build/vite-package.config";

export default definePackageConfig({
  packageUrl: import.meta.url,
  name: "MohSsoFramework",
  entries: { index: "./src/index.ts", testing: "./src/testing.ts", vite: "./src/vite.ts" },
});
