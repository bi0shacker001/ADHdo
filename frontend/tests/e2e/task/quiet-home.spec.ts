import {test, expect} from '../../support/fixtures'
import {ProjectFactory} from '../../factories/project'
import {TaskFactory} from '../../factories/task'
import {createDefaultViews} from '../project/prepareProjects'

test('return after one week surfaces a ready action and an independent deadline', async ({authenticatedPage: page}) => {
	const [{id: household}, {id: care}, {id: inbox}] = await ProjectFactory.create(3, {
		title: (index: number) => ['Household', 'Personal', 'Inbox'][index - 1],
		area_visibility: (index: number) => index === 2 ? 'private' : 'project',
	})
	await createDefaultViews(household)
	await createDefaultViews(care, 5)
	await createDefaultViews(inbox, 9)

	const now = new Date()
	const weekAgo = new Date(now.getTime() - 7 * 86_400_000).toISOString()
	const deadline = new Date(now.getFullYear(), now.getMonth(), now.getDate(), 16).toISOString()
	await TaskFactory.create(100, {
		title: (index: number) => `Inbox entry ${index}`,
		project_id: inbox,
		created: weekAgo,
	})
	await TaskFactory.create(30, {
		id: (index: number) => 100 + index,
		title: (index: number) => `Expired routine ${index}`,
		project_id: care,
		task_type: 'self_care',
		effort: 1,
		start_date: new Date(now.getTime() - 7 * 86_400_000 - 3_600_000).toISOString(),
		end_date: new Date(now.getTime() - 7 * 86_400_000 - 1_800_000).toISOString(),
		repeat_after: 86_400,
		created: weekAgo,
	}, false)
	await TaskFactory.create(2, {
		id: (index: number) => 130 + index,
		title: (index: number) => index === 1 ? 'Refill the soap' : 'Return the keys',
		project_id: household,
		task_type: 'household_chore',
		effort: (index: number) => index === 1 ? 1 : null,
		due_date: (index: number) => index === 2 ? deadline : null,
		created: weekAgo,
	}, false)

	const mutations: string[] = []
	page.on('request', request => {
		const url = new URL(request.url())
		if (/\/api\/v[12]\/.*tasks/.test(url.pathname) && ['POST', 'PUT', 'PATCH', 'DELETE'].includes(request.method())) {
			mutations.push(url.pathname)
		}
	})
	await page.goto('/')
	const plan = page.locator('section').filter({has: page.getByRole('heading', {name: 'What fits now', exact: true})})
	await expect(plan.getByRole('link', {name: 'Refill the soap'})).toBeVisible()
	const deadlines = page.locator('section').filter({has: page.getByRole('heading', {name: 'Deadlines', exact: true})})
	await expect(deadlines.getByRole('link', {name: 'Return the keys'})).toBeVisible()
	await expect(page.getByText(/Inbox entry|Expired routine/)).toHaveCount(0)

	for (const budget of ['8', '3', '0']) {
		await plan.getByLabel('Available effort points').fill(budget)
		await plan.getByRole('button', {name: 'Suggest tasks'}).click()
		await expect(deadlines.getByRole('link', {name: 'Return the keys'})).toBeVisible()
	}
	await expect(plan.getByText('No tasks fit the current plan.')).toBeVisible()
	expect(mutations).toEqual([])
	await page.getByRole('link', {name: 'Browse all tasks'}).click()
	await expect(page).toHaveURL(/\/tasks\/catalog$/)
})
