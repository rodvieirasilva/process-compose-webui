import fs from 'node:fs';
import { defineConfig } from '@playwright/test';

// Use the system Chrome/Chromium (no browser download in CI or locally).
const candidates = [
	process.env.CHROME_BIN,
	'/usr/bin/chromium',
	'/usr/bin/google-chrome',
	'/usr/bin/chromium-browser'
].filter((p): p is string => Boolean(p));
const executablePath = candidates.find((p) => fs.existsSync(p));

export default defineConfig({
	testDir: './e2e',
	timeout: 30_000,
	fullyParallel: false,
	workers: 1,
	forbidOnly: true,
	retries: process.env.CI ? 1 : 0,
	reporter: [['list']],
	use: {
		baseURL: process.env.E2E_BASE_URL ?? 'http://127.0.0.1:18081',
		viewport: { width: 1280, height: 820 },
		colorScheme: 'dark',
		trace: 'retain-on-failure',
		launchOptions: executablePath ? { executablePath } : {}
	},
	projects: [{ name: 'chromium', use: { browserName: 'chromium' } }]
});
