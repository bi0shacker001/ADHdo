import {test, expect} from '../../support/fixtures'
import {ProjectFactory} from '../../factories/project'
import {TaskFactory} from '../../factories/task'
import {UserFactory} from '../../factories/user'
import {UserProjectFactory} from '../../factories/users_project'
import {login} from '../../support/authenticateUser'
import {createDefaultViews} from '../project/prepareProjects'

test('optional task support changes only the signed-in account presentation and can be cleared', async ({page, browser, baseURL, apiContext}) => {
	const [owner, collaborator] = await UserFactory.create(2)
	const [{id: projectId}] = await ProjectFactory.create(1, {owner_id: owner.id}) as {id: number}[]
	await createDefaultViews(projectId)
	await UserProjectFactory.create(1, {project_id: projectId, user_id: collaborator.id, permission: 1})
	const due = new Date(Math.floor(Date.now() / 1000) * 1000 - 3_600_000).toISOString()
	await TaskFactory.create(2, {
		project_id: projectId,
		created_by_id: owner.id,
		title: (index: number) => index === 1 ? 'File a form' : 'Clear the table',
		effort: 2,
		due_date: (index: number) => index === 1 ? due : null,
		created: new Date(Date.parse(due) - 3_600_000).toISOString(),
	})

	const otherContext = await browser.newContext({baseURL})
	try {
		const otherPage = await otherContext.newPage()
		await login(page, apiContext, owner)
		await login(otherPage, apiContext, collaborator)
		const writes: string[] = []
		page.on('request', request => {
			const url = new URL(request.url())
			if (/\/api\/v[12]\/.*tasks/.test(url.pathname) && ['POST', 'PUT', 'PATCH', 'DELETE'].includes(request.method())) {
				writes.push(url.pathname)
			}
		})

		await page.goto('/')
		const plan = page.locator('section').filter({has: page.getByRole('heading', {name: 'What fits now', exact: true})})
		await plan.getByLabel('Available effort points').fill('4')
		await plan.getByRole('button', {name: 'Suggest tasks'}).click()
		await expect(plan.getByRole('button', {name: 'Complete', exact: true})).toHaveCount(1)

		await page.getByRole('link', {name: 'Set up task support (optional)'}).click()
		await expect(page.getByLabel('Starting a task')).toHaveValue('unanswered')
		await page.getByLabel('Starting a task').selectOption('harder')
		await page.getByLabel('Estimating effort').selectOption('easier')
		await page.getByLabel('Home plan').selectOption('checklist')
		await page.getByLabel('Show effort beside each task').uncheck()
		await page.getByRole('button', {name: 'Save', exact: true}).click()
		await expect(page.getByText('Task preferences saved.')).toBeVisible()
		await page.reload()
		await expect(page.getByLabel('Starting a task')).toHaveValue('harder')
		await expect(page.getByLabel('Home plan')).toHaveValue('checklist')

		await page.goto('/')
		await expect(plan.getByRole('button', {name: 'Complete', exact: true})).toHaveCount(2)
		await expect(plan.getByRole('link', {name: 'File a form', exact: true})).toBeVisible()
		await expect(plan.getByRole('link', {name: 'Clear the table', exact: true})).toBeVisible()
		await expect(plan.getByText(/· 2 points/)).toHaveCount(0)
		const deadlines = page.locator('section').filter({has: page.getByRole('heading', {name: 'Deadlines', exact: true})})
		await expect(deadlines.getByRole('link', {name: 'File a form', exact: true})).toBeVisible()

		// The collaborator shares the same project, not the owner's preferences.
		await otherPage.goto('/user/settings/task-support')
		await expect(otherPage.getByLabel('Starting a task')).toHaveValue('unanswered')
		await expect(otherPage.getByLabel('Home plan')).toHaveValue('next')
		await expect(otherPage.getByLabel('Show effort beside each task')).toBeChecked()

		await page.goto('/user/settings/task-support')
		await page.getByRole('button', {name: 'Clear answers and preferences'}).click()
		await expect(page.getByText('Task preferences cleared.')).toBeVisible()
		await page.reload()
		await expect(page.getByLabel('Starting a task')).toHaveValue('unanswered')
		await expect(page.getByLabel('Home plan')).toHaveValue('next')
		await expect(page.getByLabel('Show effort beside each task')).toBeChecked()
		await expect(page.getByRole('button', {name: 'Clear answers and preferences'})).toBeDisabled()

		await page.goto('/')
		await expect(plan.getByRole('button', {name: 'Complete', exact: true})).toHaveCount(1)
		await expect(plan.getByLabel('Available effort points')).toHaveValue('4')
		await expect(deadlines.getByRole('link', {name: 'File a form', exact: true})).toBeVisible()
		expect(writes).toEqual([])
	} finally {
		await otherContext.close()
	}
})

test('an empty account can set up optional task support from Home and clear it again', async ({page, apiContext}) => {
	const [user] = await UserFactory.create(1)
	const {token} = await login(page, apiContext, user)
	const headers = {Authorization: `Bearer ${token}`}
	async function storedProfile() {
		const response = await apiContext.get('/api/v2/user', {headers})
		expect(response.ok()).toBeTruthy()
		return (await response.json()).settings?.frontend_settings?.task_support
	}
	await page.goto('/')
	const invitation = page.getByRole('link', {name: 'Set up task support (optional)'})
	await expect(invitation).toHaveCount(1)
	await expect(page.getByRole('heading', {name: 'What fits now'})).toHaveCount(0)
	expect(await storedProfile()).toBeUndefined()

	await invitation.click()
	await page.getByLabel('Starting a task').selectOption('harder')
	await page.getByLabel('Home plan').selectOption('checklist')
	// Exploring the form is not consent to persist answers.
	expect(await storedProfile()).toBeUndefined()
	await page.getByRole('button', {name: 'Save', exact: true}).click()
	await expect(page.getByText('Task preferences saved.')).toBeVisible()
	expect(await storedProfile()).toMatchObject({starting: 'harder', presentation: 'checklist'})

	await page.goto('/')
	await expect(invitation).toHaveCount(0)
	const change = page.getByRole('link', {name: 'Change how tasks are shown'})
	await expect(change).toHaveCount(1)
	await change.click()
	await expect(page.getByLabel('Starting a task')).toHaveValue('harder')
	await page.getByRole('button', {name: 'Clear answers and preferences'}).click()
	await expect(page.getByText('Task preferences cleared.')).toBeVisible()
	expect(await storedProfile()).toBeUndefined()

	await page.goto('/')
	await expect(invitation).toHaveCount(1)
	await expect(change).toHaveCount(0)
	expect(await storedProfile()).toBeUndefined()
})
