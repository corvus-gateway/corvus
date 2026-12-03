// Coding standard of the console (see CONTRIBUTING.md "Style"):
//   - ESLint "recommended" (https://eslint.org/docs/latest/rules/) and the typescript-eslint
//     "recommended" and "stylistic" rule sets (https://typescript-eslint.io/users/configs)
//   - the Rules of Hooks (https://react.dev/reference/rules)
//   - formatting: the ESLint Stylistic rules listed below (https://eslint.style/rules): double
//     quotes, semicolons, two-space indentation, trailing commas in multi-line literals.
//     Line length is not limited; short blocks may stay on one line.
// Check: npm run lint (CI fails on any warning).  Fix formatting: npm run format
import js from "@eslint/js";
import stylistic from "@stylistic/eslint-plugin";
import reactHooks from "eslint-plugin-react-hooks";
import globals from "globals";
import tseslint from "typescript-eslint";

const formatting = {
  "@stylistic/quotes": ["error", "double", { avoidEscape: true, allowTemplateLiterals: "always" }],
  "@stylistic/jsx-quotes": ["error", "prefer-double"],
  "@stylistic/semi": ["error", "always"],
  "@stylistic/no-extra-semi": "error",
  "@stylistic/member-delimiter-style": "error",
  "@stylistic/indent": ["error", 2, { SwitchCase: 1 }],
  "@stylistic/no-tabs": "error",
  // generics: `<T,>` is how a .tsx file writes a generic arrow function
  "@stylistic/comma-dangle": ["error", { arrays: "always-multiline", objects: "always-multiline", imports: "always-multiline", exports: "always-multiline", functions: "always-multiline", enums: "always-multiline", tuples: "always-multiline", generics: "ignore" }],
  "@stylistic/no-trailing-spaces": "error",
  "@stylistic/eol-last": "error",
  "@stylistic/linebreak-style": ["error", "unix"],
  "@stylistic/no-multiple-empty-lines": ["error", { max: 1, maxEOF: 0, maxBOF: 0 }],
  "@stylistic/no-multi-spaces": "error",
  "@stylistic/arrow-spacing": "error",
  "@stylistic/block-spacing": "error",
  "@stylistic/comma-spacing": "error",
  "@stylistic/key-spacing": "error",
  "@stylistic/keyword-spacing": "error",
  "@stylistic/semi-spacing": "error",
  "@stylistic/space-before-blocks": "error",
  "@stylistic/space-infix-ops": "error",
  "@stylistic/type-annotation-spacing": "error",
};

export default tseslint.config(
  { ignores: ["dist/", "node_modules/", "coverage/", "e2e/coverage/", "e2e/.tmp/"] },
  js.configs.recommended,
  { plugins: { "@stylistic": stylistic }, rules: formatting },
  {
    files: ["src/**/*.{ts,tsx}"],
    extends: [tseslint.configs.recommended, tseslint.configs.stylistic],
    languageOptions: { globals: globals.browser },
    plugins: { "react-hooks": reactHooks },
    rules: {
      "react-hooks/rules-of-hooks": "error",
      "react-hooks/exhaustive-deps": "error",
      // `x == null` (null or undefined) is the one idiomatic use of loose equality.
      eqeqeq: ["error", "always", { null: "ignore" }],
      // Debug output does not ship; reporting a failure to the browser console is fine.
      "no-console": ["error", { allow: ["warn", "error"] }],
      // `_`-prefixed names are deliberately unused (same convention as tsc's noUnused*).
      "@typescript-eslint/no-unused-vars": ["error", { argsIgnorePattern: "^_", varsIgnorePattern: "^_", caughtErrors: "none" }],
    },
  },
  {
    // unit tests (node:test), the end-to-end coverage report and tool configuration run in Node
    files: ["tests/**/*.mjs", "e2e/**/*.mjs", "*.config.{js,ts}"],
    languageOptions: { globals: globals.node },
  },
);
