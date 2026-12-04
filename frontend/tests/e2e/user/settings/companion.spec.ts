import {test, expect} from '../../../support/fixtures'

test('companion is opt-in and keeps its tone across reloads', async ({authenticatedPage: page}) => {
	await page.goto('/user/settings/companion')
	const enable = page.getByRole('button', {name: 'Enable companion'})
	const pause = page.getByRole('button', {name: 'Take a quiet moment'})
	const tone = page.getByLabel('Tone')
	await expect(enable).toBeVisible()
	await expect(pause).toHaveCount(0)

	const settingSaved = () => page.waitForResponse(response =>
		response.request().method() === 'PATCH' && response.url().endsWith('/api/v2/user/settings/general'),
	)

	const enabled = settingSaved()
	await enable.press('Enter')
	expect((await enabled).ok()).toBeTruthy()
	await expect(tone).toBeEnabled()

	const changed = settingSaved()
	await tone.selectOption('warm')
	expect((await changed).ok()).toBeTruthy()
	await page.reload()
	await expect(tone).toHaveValue('warm')
	await expect(page.getByRole('status').filter({hasText: 'Glad you stopped by.'})).toHaveCount(0)
	await pause.press('Enter')
	await expect(page.getByRole('status').filter({hasText: 'Glad you stopped by.'})).toBeVisible()

	const disabled = settingSaved()
	await page.getByRole('button', {name: 'Turn off companion'}).click()
	expect((await disabled).ok()).toBeTruthy()
	await page.reload()
	await expect(enable).toBeVisible()
	await expect(pause).toHaveCount(0)
})
