import {VueQueryPlugin} from '@tanstack/vue-query'
import {queryClient} from '@/client/queryClient'
import {accountKeys} from '@/client/queries/account'
import {describe, it, expect, beforeEach, afterEach, vi} from 'vitest'
import {mount, flushPromises, type VueWrapper} from '@vue/test-utils'
import {setActivePinia, createPinia} from 'pinia'
import {createI18n} from 'vue-i18n'
import {createRouter, createMemoryHistory} from 'vue-router'
import {AUTH_TYPES} from '@/constants/auth'
import {useAuthStore} from '@/stores/auth'
import {normalizeTaskSupport} from '@/helpers/taskSupport'
import {localDateKey} from './dayBudget'
import TaskPlan from './TaskPlan.vue'
import en from '@/i18n/lang/en.json'

const sdk = vi.hoisted(() => ({
	taskPlanRead: vi.fn(),
	patchUserSettingsRead: vi.fn(),
	patchTasksRead: vi.fn(),
	userShow: vi.fn(),
}))
vi.mock('@/client/generated', async importOriginal => ({
	...await importOriginal<typeof import('@/client/generated')>(),
	...sdk,
}))
vi.mock('@/composables/useProjects', () => ({useProjects: () => ({projects: {1: {max_permission: 1}}})}))

const i18n = createI18n({legacy: false, locale: 'en', messages: {en}})
let wrapper: VueWrapper | undefined

function setProfile(taskSupport: ReturnType<typeof normalizeTaskSupport> | null) {
	queryClient.setQueryData(accountKeys.user(1), {
		id: 1, username: 'user1', is_local_user: true,
		settings: {frontend_settings: {effort_budget_today: {date: localDateKey(new Date()), budget: 4}, task_support: taskSupport}},
	})
}

describe('Home task plan presentation', () => {
	beforeEach(() => {
		vi.clearAllMocks()
		queryClient.clear()
		setActivePinia(createPinia())
		const tasks = [
			{id: 7, project_id: 1, title: 'First task', effort: 2, deadline: '2026-12-26T00:01:00Z', recommended_at: '2026-12-25T00:01:00Z'},
			{id: 8, project_id: 1, title: 'Second task', effort: 2},
		]
		sdk.taskPlanRead.mockResolvedValue({data: {selected: tasks, unfit: [], conflicts: [], used: 4, done_today: 0}})
		useAuthStore().setSession({id: 1, type: AUTH_TYPES.USER, exp: 0})
		setProfile(null)
	})
	afterEach(() => {
		wrapper?.unmount()
		wrapper = undefined
	})

	it('renders the existing plan as one action or checklist without touching tasks or deadlines', async () => {
		const router = createRouter({
			history: createMemoryHistory(),
			routes: [
				{path: '/', component: TaskPlan},
				{path: '/tasks/:id', name: 'task.detail', component: TaskPlan},
				{path: '/user/settings/task-support', name: 'user.settings.task-support', component: TaskPlan},
			],
		})
		await router.push('/')
		await router.isReady()
		wrapper = mount(TaskPlan, {global: {
			plugins: [i18n, router, [VueQueryPlugin, {queryClient}]],
			stubs: {XButton: {template: '<button><slot /></button>'}},
		}})
		await flushPromises()
		await vi.waitFor(() => expect(wrapper!.text()).toContain('First task'))
		expect(wrapper.text()).not.toContain('Second task')
		expect(wrapper.text()).toContain('2 points')
		expect(wrapper.text()).toMatch(/(?:Was due|Due) Dec 2[56]/)

		setProfile(normalizeTaskSupport({version: 1, presentation: 'checklist', starting: 'harder', show_effort: false}))
		await flushPromises()
		expect(wrapper.text()).toContain('First task')
		expect(wrapper.text()).toContain('Second task')
		expect(wrapper.text()).not.toContain('· 2 points')
		expect(wrapper.text()).toMatch(/(?:Was due|Due) Dec 2[56]/)
		expect((wrapper.get('#task-plan-budget').element as HTMLInputElement).value).toBe('4')
		expect(sdk.taskPlanRead.mock.calls.every(([input]) => input.query.budget === 4)).toBe(true)
		expect(sdk.patchUserSettingsRead).not.toHaveBeenCalled()
		expect(sdk.patchTasksRead).not.toHaveBeenCalled()

		setProfile(null)
		await flushPromises()
		expect(wrapper.text()).not.toContain('Second task')
		expect(wrapper.text()).toContain('2 points')
	})
})
