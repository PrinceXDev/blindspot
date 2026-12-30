import { defineConfig, devices } from "@playwright/test";

const baseURL = "http://127.0.0.1:3000";
export default defineConfig({
  testDir: "./tests",
  use: { baseURL },
  webServer: { command: "npm start", url: baseURL },
  projects: [
    { name: "desktop", use: devices["Desktop Chrome"] },
    { name: "mobile", use: devices["iPhone 13"] },
    { name: "tablet", use: devices["iPad Pro 11"] },
  ],
});
