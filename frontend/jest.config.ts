import type { Config } from "jest";
import nextJest from "next/jest.js";

const createJestConfig = nextJest({ dir: "./" });

const config: Config = {
  testEnvironment: "jsdom",
  setupFilesAfterEach: undefined, // см. jest.setup.ts ниже
  setupFilesAfterEnv: ["<rootDir>/jest.setup.ts"],
  moduleNameMapper: {
    "^@/(.*)$": "<rootDir>/src/$1",
  },
  testMatch: ["<rootDir>/src/**/*.test.{ts,tsx}"],
  collectCoverageFrom: [
    "src/lib/**/*.{ts,tsx}",
    "src/components/**/*.{ts,tsx}",
    "!src/components/ui/**", // shadcn — не тестируем
    "!src/lib/api/generated.ts", // кодогенерация
  ],
  // EventSource / indexedDB отсутствуют в jsdom — мокаем глобально
  globals: {
    "ts-jest": { tsconfig: { jsx: "react-jsx" } },
  },
};

export default createJestConfig(config);