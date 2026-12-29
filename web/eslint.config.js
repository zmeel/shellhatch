import eslint from "@eslint/js";
import { defineConfig } from "eslint/config";
import typescriptEslint from "typescript-eslint";

const noHtmlFromStrings = ["innerHTML", "outerHTML", "insertAdjacentHTML", "srcdoc"].map(
  (property) => ({ property, message: "Use textContent and DOM calls instead (M-15)." }),
);

export default defineConfig(
  { ignores: ["dist/", "limitprobe/"] },
  eslint.configs.recommended,
  typescriptEslint.configs.strictTypeChecked,
  {
    languageOptions: { parserOptions: { projectService: true } },
    linterOptions: { noInlineConfig: true },
    rules: {
      "max-lines-per-function": [
        "error",
        { max: 20, skipBlankLines: false, skipComments: false, IIFEs: true },
      ],
      complexity: ["error", 8],
      "max-depth": ["error", 3],
      "no-eval": "error",
      "no-implied-eval": "error",
      "no-restricted-properties": ["error", ...noHtmlFromStrings],
      "@typescript-eslint/no-floating-promises": [
        "error",
        { allowForKnownSafeCalls: [{ from: "package", package: "node:test", name: "test" }] },
      ],
    },
  },
);
