import {test, expect} from '../../support/fixtures'
import {ProjectFactory} from '../../factories/project'
import {TaskFactory} from '../../factories/task'
import {createDefaultViews} from '../project/prepareProjects'

test('skips a recommendation without changing the task deadline', async ({authenticatedPage: page}) => {
	const [{id: projectId}] = await ProjectFactory.create(1) as {id: number}[]
	await createDefaultViews(projectId)
	const due = new Date(Math.floor(Date.now() / 1000) * 1000 - 3_600_000).toISOString()
	const [{id}] = await TaskFactory.create(1, {
		project_id: projectId,
		title: 'Air the room',
		due_date: due,
		created: new Date(Date.parse(due) - 3_600_000).toISOString(),
	}) as {id: number}[]

	await page.goto(`/tasks/${id}`)
	const effort = page.getByLabel('Effort points', {exact: true})
	await expect(effort).toHaveValue('')
	await expect(effort).toHaveAccessibleDescription('1 is a few minutes. 20 is a whole good day.')
	// Effort is kept per person, so the detail view saves it through the person's own effort.
	const saved = page.waitForResponse(response =>
		response.url().endsWith(`/api/v2/tasks/${id}/my-effort`) && response.request().method() === 'PUT',
	)
	await effort.selectOption('1')
	expect((await saved).ok()).toBe(true)
	await page.reload()
	await expect(effort).toHaveValue('1')

	await page.goto('/')
	const plan = page.locator('section').filter({has: page.getByRole('heading', {name: 'What fits now'})})
	await plan.getByLabel('Available effort points').fill('25')
	await plan.getByRole('button', {name: 'Suggest tasks'}).click()
	await expect(plan.getByRole('link', {name: 'Air the room'})).toBeVisible()
	const deadline = page.locator('section').filter({has: page.getByRole('heading', {name: 'Deadlines', exact: true})})
	await expect(deadline.getByRole('link', {name: 'Air the room'})).toBeVisible()
	const deferred = page.waitForResponse(response =>
		response.url().endsWith(`/api/v2/tasks/${id}`) && response.request().method() === 'PATCH',
	)
	await plan.getByRole('button', {name: 'Skip', exact: true}).click()
	const response = await deferred
	expect(response.ok()).toBe(true)
	const task = await response.json()
	expect(Date.parse(task.due_date)).toBe(Date.parse(due))
	expect(task.done).toBe(false)
	await expect(plan.getByText('No tasks fit the current plan.')).toBeVisible()
	await expect(deadline.getByRole('link', {name: 'Air the room'})).toBeVisible()
})

test('completed points still count after lowering the budget, and a low day is for today only', async ({authenticatedPage: page}) => {
	const [{id: projectId}] = await ProjectFactory.create(1) as {id: number}[]
	await createDefaultViews(projectId)
	await TaskFactory.create(2, {
		project_id: projectId,
		title: (index: number) => index === 1 ? 'Water the plants' : 'Sort the mail',
		effort: 2,
		created: new Date(Date.now() - 3_600_000).toISOString(),
	})

	await page.goto('/')
	const plan = page.locator('section').filter({has: page.getByRole('heading', {name: 'What fits now'})})
	await plan.getByLabel('Available effort points').fill('4')
	await plan.getByRole('button', {name: 'Suggest tasks'}).click()
	await plan.getByRole('button', {name: 'Complete', exact: true}).click()
	await expect(plan.getByText('2 of 4 points done today')).toBeVisible()

	await plan.getByLabel('Available effort points').fill('2')
	await plan.getByRole('button', {name: 'Suggest tasks'}).click()
	await expect(plan.getByText("That's today's budget. Anything else can wait.")).toBeVisible()
	await expect(plan.getByRole('button', {name: 'Complete', exact: true})).toHaveCount(0)

	await plan.getByRole('button', {name: 'Low day', exact: true}).click()
	await expect(plan.getByText('Low day: a smaller budget, just for today.')).toBeVisible()
	await plan.getByRole('button', {name: 'Back to my usual budget'}).click()
	await expect(plan.getByRole('button', {name: 'Low day', exact: true})).toBeVisible()
})
