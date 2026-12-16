import {test, expect} from '../../support/fixtures'
import {ProjectFactory} from '../../factories/project'
import {TaskFactory} from '../../factories/task'
import {UserFactory} from '../../factories/user'
import {UserProjectFactory} from '../../factories/users_project'
import {login} from '../../support/authenticateUser'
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
	const deadline = new Date(now.getTime() - 86_400_000).toISOString()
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
	await TaskFactory.create(3, {
		id: (index: number) => 130 + index,
		title: (index: number) => ['Refill the soap', 'Submit the school form', 'Weekly cleaning cadence'][index - 1],
		project_id: household,
		task_type: (index: number) => index === 2 ? 'ordinary' : 'household_chore',
		effort: (index: number) => index === 1 ? 1 : null,
		due_date: (index: number) => [null, deadline, weekAgo][index - 1],
		repeat_after: (index: number) => index === 3 ? 7 * 86_400 : null,
		created: weekAgo,
	}, false)

	const mutations: string[] = []
	page.on('request', request => {
		const url = new URL(request.url())
		if (/\/api\/v[12]\/.*tasks/.test(url.pathname) && ['POST', 'PUT', 'PATCH', 'DELETE'].includes(request.method())) {
			mutations.push(url.pathname)
		}
	})
	await page.addInitScript(projectIds => {
		localStorage.setItem('projectHistory', JSON.stringify(projectIds.map(id => ({id}))))
	}, [household, inbox])
	await page.goto('/')
	const plan = page.locator('section').filter({has: page.getByRole('heading', {name: 'What fits now', exact: true})})
	const nextAction = plan.getByRole('link', {name: 'Refill the soap'})
	await expect(nextAction).toBeVisible()
	await expect(plan.getByRole('button', {name: 'Complete', exact: true})).toHaveCount(1)
	expect(await nextAction.evaluate(link => {
		const budget = document.getElementById('task-plan-budget')
		return budget !== null && Boolean(link.compareDocumentPosition(budget) & Node.DOCUMENT_POSITION_FOLLOWING)
	})).toBe(true)
	await nextAction.focus()
	await page.keyboard.press('Tab')
	await expect(plan.getByRole('button', {name: 'Complete', exact: true})).toBeFocused()
	const deadlines = page.locator('section').filter({has: page.getByRole('heading', {name: 'Deadlines', exact: true})})
	await expect(deadlines.getByRole('link', {name: 'Submit the school form'})).toBeVisible()
	await expect(deadlines.getByText(/^Was due /)).toBeVisible()
	await expect(deadlines.getByText('Overdue', {exact: false})).toHaveCount(0)
	// Project history exists, but Last viewed stays hidden until the user turns it on.
	await expect(page.getByRole('heading', {level: 2, name: /^(What fits now|Deadlines|No effort yet|Last viewed)$/}))
		.toHaveText(['What fits now', 'Deadlines', 'No effort yet'])
	const unsized = page.locator('section').filter({has: page.getByRole('heading', {name: 'No effort yet', exact: true})})
	const keptQuiet = async () => {
		// Nothing old floods the plan or the deadlines. Tasks with no effort get a short list of their own.
		await expect(plan.getByText(/Inbox entry|Expired routine|Weekly cleaning cadence/)).toHaveCount(0)
		await expect(deadlines.getByText(/Inbox entry|Expired routine|Weekly cleaning cadence/)).toHaveCount(0)
		await expect(unsized.getByRole('link')).toHaveCount(3)
		await expect(page.getByText(/Expired routine/)).toHaveCount(0)
	}
	await keptQuiet()

	for (const budget of ['8', '3', '0']) {
		await plan.getByLabel('Available effort points').fill(budget)
		await plan.getByRole('button', {name: 'Suggest tasks'}).click()
		await expect(deadlines.getByRole('link', {name: 'Submit the school form'})).toBeVisible()
	}
	await expect(plan.getByText('No tasks fit the current plan.')).toBeVisible()
	expect(mutations).toEqual([])

	await plan.getByLabel('Available effort points').fill('1')
	await plan.getByRole('button', {name: 'Suggest tasks'}).click()
	const skip = plan.getByRole('button', {name: 'Skip', exact: true})
	await expect(skip).toBeEnabled()
	const recommendation = page.waitForResponse(response =>
		response.request().method() === 'PATCH' && new URL(response.url()).pathname === '/api/v2/tasks/131',
	)
	await skip.press('Enter')
	const skipped = await recommendation
	expect(skipped.ok()).toBe(true)
	const deferredTask = await skipped.json()
	expect(Date.parse(deferredTask.recommend_after)).toBeGreaterThan(now.getTime())
	expect(deferredTask.done).toBe(false)
	await expect(plan.getByRole('heading', {name: 'What fits now', exact: true})).toBeFocused()
	await expect(plan.getByText('No tasks fit the current plan.')).toBeVisible()
	await expect(deadlines.getByRole('link', {name: 'Submit the school form'})).toBeVisible()
	await keptQuiet()
	expect(mutations).toEqual(['/api/v2/tasks/131'])

	await page.getByRole('link', {name: 'Browse all tasks'}).click()
	await expect(page).toHaveURL(/\/tasks\/catalog$/)
})

test('seven-day return keeps private care separate from household completion and the school deadline', async ({page, browser, baseURL, apiContext}) => {
	const [owner, collaborator] = await UserFactory.create(2)
	const [{id: household}, {id: ownerCare}, {id: collaboratorCare}] = await ProjectFactory.create(3, {
		title: (index: number) => ['Shared household', 'Owner personal area', 'Collaborator personal area'][index - 1],
		owner_id: (index: number) => index === 3 ? collaborator.id : owner.id,
		area_visibility: (index: number) => index === 1 ? 'project' : 'private',
	})
	await UserProjectFactory.create(1, {project_id: household, user_id: collaborator.id, permission: 1})
	const now = Date.now()
	const day = 86_400_000
	const anchor = now - 7 * day - 3_600_000
	const oldCompletion = new Date(now - 7_200_000).toISOString()
	const privateTitles = ['Owner private routine', 'Collaborator private routine']
	await TaskFactory.create(5, {
		title: (index: number) => [...privateTitles, 'Submit the school form', 'Reset the kitchen', 'Expired owner routine'][index - 1],
		project_id: (index: number) => [ownerCare, collaboratorCare, household, household, ownerCare][index - 1],
		created_by_id: (index: number) => index === 2 ? collaborator.id : owner.id,
		task_type: (index: number) => ['self_care', 'self_care', 'ordinary', 'household_chore', 'self_care'][index - 1],
		effort: (index: number) => index === 3 ? null : 1,
		start_date: (index: number) => index <= 2 || index === 5 ? new Date(anchor).toISOString() : null,
		end_date: (index: number) => index <= 2 ? new Date(anchor + 7_200_000).toISOString()
			: index === 5 ? new Date(anchor + 1_800_000).toISOString() : null,
		due_date: (index: number) => index === 3 ? new Date(now - 3_600_000).toISOString() : null,
		repeat_after: (index: number) => index === 3 ? null : day / 1000,
		repeat_mode: (index: number) => index === 4 ? 2 : 0,
		done_at: (index: number) => index === 4 ? oldCompletion : null,
	})

	const otherContext = await browser.newContext({baseURL})
	try {
		const otherPage = await otherContext.newPage()
		await login(page, apiContext, owner)
		await login(otherPage, apiContext, collaborator)
		for (const [index, accountPage] of [page, otherPage].entries()) {
			await accountPage.goto('/')
			const plan = accountPage.locator('section').filter({has: accountPage.getByRole('heading', {name: 'What fits now', exact: true})})
			const deadlines = accountPage.locator('section').filter({has: accountPage.getByRole('heading', {name: 'Deadlines', exact: true})})
			await expect(plan.getByRole('link', {name: privateTitles[index], exact: true})).toBeVisible()
			await expect(plan.getByRole('button', {name: 'Complete', exact: true})).toHaveCount(1)
			await expect(deadlines.getByRole('link', {name: 'Submit the school form', exact: true})).toHaveAttribute('href', '/tasks/3')
			await expect(accountPage.getByText(privateTitles[1 - index], {exact: true})).toHaveCount(0)
			await expect(accountPage.getByText('Expired owner routine', {exact: true})).toHaveCount(0)

			await accountPage.getByRole('link', {name: 'Self Care', exact: true}).click()
			await expect(accountPage.getByRole('heading', {name: 'Self Care', exact: true})).toBeVisible()
			await expect(accountPage.getByRole('link', {name: privateTitles[index], exact: true})).toBeVisible()
			// Open now lists only the routine whose window is open; All routines lists every routine.
			const openNow = accountPage.locator('section.content > ul').first()
			await expect(openNow.getByRole('link', {name: privateTitles[index], exact: true})).toBeVisible()
			await expect(openNow.getByText('Expired owner routine', {exact: true})).toHaveCount(0)
			await expect(accountPage.locator('section.content details li')).toHaveCount(index === 0 ? 2 : 1)
			await expect(accountPage.getByText(privateTitles[1 - index], {exact: true})).toHaveCount(0)
		}

		await otherPage.goto('/tasks/4')
		const lastDone = otherPage.locator('.property-household-last-done time')
		const condition = otherPage.locator('.property-household-condition')
		await expect(lastDone).toHaveAttribute('datetime', oldCompletion)
		await expect(condition).toContainText('Fresh')
		const completion = otherPage.waitForResponse(response =>
			response.request().method() === 'PATCH' && new URL(response.url()).pathname === '/api/v2/tasks/4',
		)
		await otherPage.getByRole('button', {name: 'Mark task done!'}).click()
		const response = await completion
		expect(response.ok()).toBe(true)
		const updated = await response.json()
		const completedAt = new Date(updated.done_at).toISOString()
		expect(Date.parse(completedAt)).toBeGreaterThan(Date.parse(oldCompletion))
		await expect(lastDone).toHaveAttribute('datetime', completedAt)
		await expect(condition).toContainText('Fresh')

		await page.goto('/tasks/4')
		// The write response retains milliseconds; persisted SQLite task times use whole seconds.
		const persistedCompletion = Math.floor(Date.parse(completedAt) / 1000) * 1000
		await expect(page.locator('.property-household-last-done time')).toHaveAttribute('datetime', new Date(persistedCompletion).toISOString())
		await expect(page.locator('.property-household-condition')).toContainText('Fresh')
	} finally {
		await otherContext.close()
	}
})

test('Self Care saves one private routine without project setup', async ({page, apiContext}) => {
	const [user] = await UserFactory.create(1)
	await login(page, apiContext, user)
	await page.goto('/self-care')

	const saves: string[] = []
	page.on('request', request => {
		if (request.method() === 'POST' && new URL(request.url()).pathname === '/api/v2/self-care/tasks') {
			saves.push(request.url())
		}
	})

	const title = page.getByLabel('Routine title')
	const save = page.getByRole('button', {name: 'Save private routine'})
	await title.fill('Take a quiet break')
	await page.getByLabel('Repeat interval').selectOption({label: 'Once'})
	await page.getByLabel('Window starts').fill('2026-12-04T09:00')
	await page.getByLabel('Window ends').fill('2026-12-04T08:00')
	await save.click()
	await expect(page.getByRole('alert')).toHaveText('Choose an end time after the start time.')
	await expect(title).toHaveValue('Take a quiet break')
	expect(saves).toHaveLength(0)

	await page.getByLabel('Repeat interval').selectOption({label: 'Every day'})
	await page.getByLabel('From', {exact: true}).fill('09:00')
	await page.getByLabel('Until', {exact: true}).fill('10:00')
	const response = page.waitForResponse(response => response.request().method() === 'POST'
		&& new URL(response.url()).pathname === '/api/v2/self-care/tasks')
	await save.click()
	const created = await response
	expect(created.status()).toBe(201)
	expect(await created.json()).toMatchObject({title: 'Take a quiet break', task_type: 'self_care', repeat_after: 86400, carry_over: false})
	await expect(title).toBeFocused()
	await page.getByText('All routines', {exact: true}).click()
	await expect(page.locator('section.content details').getByRole('link', {name: 'Take a quiet break', exact: true})).toBeVisible()
	expect(saves).toHaveLength(1)
})

test('a legacy private routine stays editable without occupying the Home suggestion', async ({page, apiContext}) => {
	const midday = new Date()
	midday.setDate(midday.getDate() - 1)
	midday.setHours(12, 0, 0, 0)
	await page.clock.setFixedTime(midday)
	const [owner] = await UserFactory.create(1)
	const [{id: privateArea}, {id: household}] = await ProjectFactory.create(2, {
		owner_id: owner.id,
		area_visibility: (index: number) => index === 1 ? 'private' : 'project',
	})
	const [legacy] = await TaskFactory.create(2, {
		title: (index: number) => index === 1 ? 'Legacy routine without a window' : 'Refill the soap',
		project_id: (index: number) => index === 1 ? privateArea : household,
		task_type: (index: number) => index === 1 ? 'self_care' : 'household_chore',
		created_by_id: owner.id,
		effort: 3,
	})
	await login(page, apiContext, owner)

	await page.goto('/')
	const plan = page.locator('section').filter({has: page.getByRole('heading', {name: 'What fits now', exact: true})})
	await expect(plan.getByRole('link', {name: 'Refill the soap', exact: true})).toBeVisible()
	await expect(page.getByText('Legacy routine without a window', {exact: true})).toHaveCount(0)

	await page.getByRole('link', {name: 'Self Care', exact: true}).click()
	await expect(page.getByText('Nothing is open right now.')).toBeVisible()
	await page.getByText('All routines', {exact: true}).click()
	await expect(page.getByRole('link', {name: 'Legacy routine without a window', exact: true})).toBeVisible()
	await expect(page.getByText('Set a start and end time to include this routine in Home suggestions.')).toBeVisible()

	const routinePath = `/api/v2/tasks/${legacy.id}`
	let updates = 0
	page.on('request', request => {
		if (request.method() === 'PATCH' && new URL(request.url()).pathname === routinePath) {
			updates++
		}
	})
	const edit = page.getByRole('button', {name: 'Edit window for Legacy routine without a window'})
	await edit.press('Enter')
	const start = page.getByRole('button', {name: /^Window starts /})
	await expect(start).toBeFocused()
	await page.getByRole('button', {name: 'Save window', exact: true}).click()
	await expect(page.getByText('Choose an end time after the start time.')).toBeVisible()

	await start.click()
	const startPicker = page.getByRole('dialog', {name: 'Window starts'})
	await startPicker.getByRole('button', {name: /^Today\b/}).click()
	await startPicker.getByRole('button', {name: 'Confirm', exact: true}).click()
	await page.getByRole('button', {name: /^Window ends /}).click()
	const endPicker = page.getByRole('dialog', {name: 'Window ends'})
	await endPicker.getByRole('button', {name: /^Tomorrow\b/}).click()
	await endPicker.getByRole('button', {name: 'Confirm', exact: true}).click()
	expect(updates).toBe(0)

	const updated = page.waitForResponse(response =>
		response.request().method() === 'PATCH' && new URL(response.url()).pathname === routinePath,
	)
	await page.getByRole('button', {name: 'Save window', exact: true}).click()
	const response = await updated
	expect(response.ok()).toBe(true)
	const savedWindow = await response.json()
	expect(Date.parse(savedWindow.start_date)).toBeLessThan(Date.parse(savedWindow.end_date))
	expect(savedWindow.done).toBe(false)
	await expect(page.getByText('Routine window saved.')).toBeVisible()
	await expect(edit).toBeFocused()
	await page.reload()
	// The routine list starts folded after a reload.
	await page.getByText('All routines', {exact: true}).click()
	await expect(edit).toBeVisible()
	await expect(page.getByText('Set a start and end time to include this routine in Home suggestions.')).toHaveCount(0)
	expect(updates).toBe(1)
})
