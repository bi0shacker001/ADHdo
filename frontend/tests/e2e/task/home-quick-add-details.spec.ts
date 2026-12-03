import type {Request} from '@playwright/test'
import {test, expect} from '../../support/fixtures'
import {ProjectFactory} from '../../factories/project'
import {UserFactory} from '../../factories/user'
import {createDefaultViews} from '../project/prepareProjects'
import {login} from '../../support/authenticateUser'

function isTaskCreate(request: Request) {
	return request.method() === 'POST' && /\/api\/v2\/projects\/\d+\/tasks(?:\/bulk)?$/.test(new URL(request.url()).pathname)
}

test('expands the existing Home quick add and saves a single complete task', async ({page, apiContext}) => {
	const [{id: projectId}] = await ProjectFactory.create(1, {title: 'Family area', area_visibility: 'project'})
	await createDefaultViews(projectId)
	const [user] = await UserFactory.create(1, {id: 1, default_project_id: projectId})
	await login(page, apiContext, user)
	await page.goto('/')

	const requests: Request[] = []
	page.on('request', request => {
		if (isTaskCreate(request)) requests.push(request)
	})
	const title = page.getByRole('textbox', {name: 'Add a task…'})
	const details = page.getByRole('button', {name: 'Add details'})
	const destination = page.getByLabel('Project or functional area')
	const description = page.getByRole('textbox', {name: 'Description'})
	const save = page.getByRole('button', {name: 'Save', exact: true})

	await expect(destination).toBeHidden()
	await title.fill('Compact workflow still works')
	const compact = page.waitForResponse(response => isTaskCreate(response.request()))
	await title.press('Enter')
	expect((await compact).ok()).toBe(true)
	expect(requests).toHaveLength(1)
	expect(new URL(requests[0]!.url()).pathname).toMatch(/\/tasks\/bulk$/)

	await title.fill('Plan the hallway cleanup')
	await details.press('Enter')
	await expect(destination).toBeFocused()
	await expect(title).toHaveValue('Plan the hallway cleanup')
	await destination.selectOption(String(projectId))
	await description.fill('Keep the <fragile> items separate.')
	await page.getByLabel('Task type').selectOption('household_chore')
	await page.getByLabel('Effort points').selectOption('5')
	await page.getByRole('button', {name: /Due date.*Choose/i}).click()
	const datePopup = page.getByRole('dialog', {name: 'Due date'})
	await datePopup.getByRole('button', {name: 'Tomorrow'}).click()
	await datePopup.getByRole('button', {name: 'Confirm', exact: true}).click()
	await destination.press('Escape')
	await expect(title).toBeFocused()
	await details.click()
	await expect(description).toHaveValue('Keep the <fragile> items separate.')
	await expect(page.getByLabel('Effort points')).toHaveValue('5')
	expect(requests).toHaveLength(1)

	await title.fill('  ')
	await save.click()
	await expect(page.getByRole('alert').filter({hasText: 'Please specify a title.'})).toBeVisible()
	expect(requests).toHaveLength(1)
	await title.fill('Plan the hallway cleanup')

	const path = `**/api/v2/projects/${projectId}/tasks`
	await page.route(path, async route => {
		if (route.request().method() !== 'POST') return route.continue()
		await route.fulfill({status: 422, contentType: 'application/problem+json', body: JSON.stringify({status: 422, detail: 'Synthetic validation failure'})})
	})
	await save.click()
	await expect(page.getByRole('alert').filter({hasText: 'Your draft is still here'})).toBeVisible()
	await expect(title).toHaveValue('Plan the hallway cleanup')
	await expect(description).toHaveValue('Keep the <fragile> items separate.')
	await page.unroute(path)
	expect(requests).toHaveLength(2)

	const saved = page.waitForResponse(response => isTaskCreate(response.request()) && response.status() === 201)
	await save.evaluate((element: HTMLElement) => {
		element.click()
		element.click()
	})
	const result = await (await saved).json()
	await expect(title).toHaveValue('')
	expect(requests).toHaveLength(3)
	expect(result).toMatchObject({title: 'Plan the hallway cleanup', description: 'Keep the &lt;fragile&gt; items separate.', project_id: projectId, task_type: 'household_chore', effort: 5})
	expect(new Date(result.due_date).getFullYear()).toBeGreaterThan(2000)

	await details.click()
	await title.fill('Discard this draft')
	await description.fill('Discard this too')
	await page.getByRole('button', {name: 'Cancel', exact: true}).click()
	await expect(title).toBeFocused()
	await expect(title).toHaveValue('')
	await details.click()
	await expect(description).toHaveValue('')
	expect(requests).toHaveLength(3)
})
