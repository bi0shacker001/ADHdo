import {test, expect} from '../../../support/fixtures'
import {UserFactory} from '../../../factories/user'
import {login} from '../../../support/authenticateUser'

test('companion is opt-in and keeps its tone after reload and seven days away', async ({authenticatedPage: page}) => {
	const returnTime = new Date()
	await page.clock.setFixedTime(new Date(returnTime.getTime() - 7 * 86_400_000))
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

	const mutations: string[] = []
	page.on('request', request => {
		const {pathname} = new URL(request.url())
		if (request.method() === 'PATCH' && pathname === '/api/v2/user/settings/general') {
			mutations.push(pathname)
		}
	})
	await page.clock.setFixedTime(returnTime)
	await page.reload()
	await expect(tone).toHaveValue('warm')
	await expect(pause).toBeVisible()
	await expect(page.getByRole('status').filter({hasText: 'Glad you stopped by.'})).toHaveCount(0)
	await pause.press('Enter')
	await expect(page.getByRole('status').filter({hasText: 'Glad you stopped by.'})).toBeVisible()
	expect(mutations).toEqual([])

	const disabled = settingSaved()
	await page.getByRole('button', {name: 'Turn off companion'}).click()
	expect((await disabled).ok()).toBeTruthy()
	await page.reload()
	await expect(enable).toBeVisible()
	await expect(pause).toHaveCount(0)
})

test('a companion preference belongs only to the account that enabled it', async ({page, browser, apiContext, baseURL}) => {
	const [first, second] = await UserFactory.create(2)
	await login(page, apiContext, first)
	await page.goto('/user/settings/companion')
	const saved = page.waitForResponse(response =>
		response.request().method() === 'PATCH' && response.url().endsWith('/api/v2/user/settings/general'),
	)
	await page.getByRole('button', {name: 'Enable companion'}).click()
	expect((await saved).ok()).toBe(true)

	const secondSession = await browser.newContext({baseURL})
	try {
		const secondPage = await secondSession.newPage()
		await login(secondPage, apiContext, second)
		await secondPage.goto('/user/settings/companion')
		await expect(secondPage.getByRole('button', {name: 'Enable companion'})).toBeVisible()
		await expect(secondPage.getByRole('button', {name: 'Take a quiet moment'})).toHaveCount(0)
	} finally {
		await secondSession.close()
	}
})
