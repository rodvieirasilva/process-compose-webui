import { test, expect, type Page } from '@playwright/test';

// Any unexpected console error/warning or uncaught exception fails the test.
// Static checks and vite build cannot see runtime errors (e.g. the blank
// screen caused by a missing QueryClient context).
function watchConsole(page: Page): string[] {
	const problems: string[] = [];
	page.on('console', (msg) => {
		if (msg.type() === 'error' || msg.type() === 'warning') {
			problems.push(`console.${msg.type()}: ${msg.text()}`);
		}
	});
	page.on('pageerror', (err) => problems.push(`pageerror: ${err.message}`));
	return problems;
}

let problems: string[] = [];

test.beforeEach(async ({ page }) => {
	problems = watchConsole(page);
});

test.afterEach(async () => {
	expect(problems, `unexpected browser errors:\n${problems.join('\n')}`).toEqual([]);
});

test('processes view renders data from both instances', async ({ page }) => {
	await page.goto('/?instance=all');
	await expect(page.getByRole('heading', { name: 'process-compose-webui' })).toBeVisible();
	await expect(page.getByText('adguard', { exact: true }).first()).toBeVisible();
	await expect(page.getByText('pc2-adguard', { exact: true }).first()).toBeVisible();
	await expect(page.getByText(/\d+ running · \d+ stopped · \d+ failed/)).toBeVisible();
	// Ports come from the BFF fan-out endpoint and health from is_ready.
	const row = page.getByText('adguard', { exact: true }).first().locator('xpath=ancestor::tr');
	await expect(row.getByText('5353, 8080')).toBeVisible();
	await expect(row.getByText('ready', { exact: true })).toBeVisible();
});

test('search filters the process table', async ({ page }) => {
	await page.goto('/');
	await expect(page.getByText('pc2-adguard', { exact: true }).first()).toBeVisible();
	await page.getByLabel('Search processes').fill('telegram');
	await expect(page.getByText('pc2-telegram-bot', { exact: true }).first()).toBeVisible();
	await expect(page.getByText('pc2-adguard', { exact: true })).toHaveCount(0);
});

test('instance selector narrows the view and updates the URL', async ({ page }) => {
	await page.goto('/');
	const select = page.getByLabel('Select instance');
	await select.selectOption('moto');
	await expect(page).toHaveURL(/instance=moto/);
	await expect(page.getByText('adguard', { exact: true }).first()).toBeVisible();
	await expect(page.getByText('pc2-adguard', { exact: true })).toHaveCount(0);
	await select.selectOption('pc2');
	await expect(page.getByText('pc2-adguard', { exact: true }).first()).toBeVisible();
});

test('process drawer opens and switches logs / details / history tabs', async ({ page }) => {
	await page.goto('/');
	await page.getByText('adguard', { exact: true }).first().click();
	const dialog = page.getByRole('dialog');
	await expect(dialog).toBeVisible();

	await expect(dialog.getByRole('tab', { name: /Logs/ })).toBeVisible();
	await dialog.getByRole('tab', { name: 'Details' }).click();
	await expect(dialog.getByText('PID', { exact: true })).toBeVisible();
	await expect(dialog.getByText('Health', { exact: true })).toBeVisible();

	await dialog.getByRole('tab', { name: 'History' }).click();
	await expect(dialog.getByText(/state transitions|→/).first()).toBeVisible();

	await dialog.getByRole('button', { name: 'Close' }).click();
	await expect(dialog).toHaveCount(0);
});

test('alerts bell opens the history panel', async ({ page }) => {
	await page.goto('/');
	await page.getByRole('button', { name: 'Alerts' }).click();
	await expect(page.getByText('Recent crashes & health failures')).toBeVisible();
	await page.getByRole('button', { name: 'Close' }).click();
	await expect(page.getByText('Recent crashes & health failures')).toHaveCount(0);
});

test('graph view renders and navigates back', async ({ page }) => {
	await page.goto('/');
	await page.getByRole('button', { name: 'Graph' }).click();
	await expect(page).toHaveURL(/\/graph$/);
	await expect(page.getByRole('button', { name: /telegram-bot/ }).first()).toBeVisible();
	await page.getByRole('button', { name: 'Processes' }).click();
	await expect(page).toHaveURL(/\/$/);
	await expect(page.getByText('adguard', { exact: true }).first()).toBeVisible();
});

test('drawer for a process on another instance queries that instance', async ({ page }) => {
	await page.goto('/?instance=all');
	await page.getByText('pc2-telegram-bot', { exact: true }).first().click();
	const dialog = page.getByRole('dialog');
	await expect(dialog).toBeVisible();
	// Logs come from pc2, not the default instance: no "process doesn't exist" toast.
	await expect(dialog.getByText(/AdGuard Home started/)).toBeVisible();
	await expect(page.getByRole('alert')).toHaveCount(0);
});

test('drawer tab and log filter are shareable via the URL', async ({ page }) => {
	await page.goto('/');
	await page.getByText('adguard', { exact: true }).first().click();
	const dialog = page.getByRole('dialog');
	await expect(dialog).toBeVisible();
	await dialog.getByLabel('Filter logs').fill('listening');
	await expect(page).toHaveURL(/lf=listening/);
	await dialog.getByRole('tab', { name: 'Details' }).click();
	await expect(page).toHaveURL(/tab=details/);

	await page.reload();
	const restored = page.getByRole('dialog');
	await expect(restored).toBeVisible();
	await expect(restored.getByRole('tab', { name: 'Details' })).toHaveAttribute(
		'data-state',
		'active'
	);
	await restored.getByRole('tab', { name: /Logs/ }).click();
	await expect(restored.getByLabel('Filter logs')).toHaveValue('listening');
});

test.describe('mobile viewport', () => {
	test.use({ viewport: { width: 390, height: 844 } });

	test('processes view renders at phone width', async ({ page }) => {
		await page.goto('/?instance=all');
		await expect(page.getByRole('heading', { name: 'process-compose-webui' })).toBeVisible();
		await expect(page.getByText('adguard', { exact: true }).first()).toBeVisible();
	});
});
