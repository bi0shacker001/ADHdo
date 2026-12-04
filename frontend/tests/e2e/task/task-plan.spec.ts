import {test, expect} from '../../support/fixtures'
import {ProjectFactory} from '../../factories/project'
import {TaskFactory} from '../../factories/task'
import {createDefaultViews} from '../project/prepareProjects'

test('estimates a task and skips its recommendation from the home plan', async ({authenticatedPage: page}) => {
	const [{id: projectId}] = await ProjectFactory.create(1) as {id: number}[]
	await createDefaultViews(projectId)
	const [{id}] = await TaskFactory.create(1, {
		project_id: projectId,
		title: 'Air the room',
	}) as {id: number}[]

	await page.goto(`/tasks/${id}`)
	const effort = page.getByLabel('Effort points', {exact: true})
	await expect(effort).toHaveValue('')
	await expect(effort).toHaveAccessibleDescription(/entire day to finish.*good-day pace/)
	const saved = page.waitForResponse(response =>
		response.url().endsWith(`/api/v2/tasks/${id}`) && response.request().method() === 'PATCH',
	)
	await effort.selectOption('1')
	expect((await saved).ok()).toBe(true)
	await page.reload()
	await expect(effort).toHaveValue('1')

	await page.goto('/')
	const plan = page.locator('section').filter({has: page.getByRole('heading', {name: 'What fits now'})})
	await plan.getByLabel('Available effort points').fill('25')
	await plan.getByRole('button', {name: 'Suggest tasks'}).click()
	await expect(plan.getByText('1 of 25 available points')).toBeVisible()
	await expect(plan.getByRole('link', {name: 'Air the room'})).toBeVisible()
	await plan.getByRole('button', {name: 'Skip', exact: true}).click()
	await expect(plan.getByText('No tasks fit the current plan.')).toBeVisible()
})
