import {describe, it, expect, beforeEach, afterEach, vi} from 'vitest'
import {mount, flushPromises, type VueWrapper} from '@vue/test-utils'
import {nextTick, reactive, ref, type Ref} from 'vue'
import {QueryClient, VueQueryPlugin} from '@tanstack/vue-query'
import {createI18n} from 'vue-i18n'
import {AUTH_TYPES, type AuthType} from '@/constants/auth'
import {normalizeTaskSupport} from '@/helpers/taskSupport'
import TaskPlan from './TaskPlan.vue'
import en from '@/i18n/lang/en.json'

type TestAuth = {
	session: {id: number, type: AuthType} | null
	info: {id: number} | null
	authUser: boolean
	isLinkShareAuth: boolean
	settings: {frontend_settings: Record<string, unknown>}
}

const fake = vi.hoisted(() => ({
	auth: undefined as unknown as TestAuth,
	pending: undefined as unknown as Ref<boolean>,
	taskPlanRead: vi.fn(),
	mutate: vi.fn(),
}))
vi.mock('@/stores/auth', () => ({useAuthStore: () => fake.auth}))
vi.mock('@/client/generated', () => ({taskPlanRead: fake.taskPlanRead}))
vi.mock('@/client/queries/account', () => ({
	useUpdateFrontendSettingsMutation: () => ({mutate: fake.mutate, isPending: fake.pending}),
}))
vi.mock('@/client/queries/taskMutations', () => ({
	useAddTaskAssigneeMutation: () => ({mutate: fake.mutate, isPending: fake.pending}),
	useUpdateTaskMutation: () => ({mutate: fake.mutate, isPending: fake.pending}),
}))
vi.mock('@/composables/useProjects', () => ({useProjects: () => ({projects: {1: {max_permission: 1}}})}))
vi.mock('@/composables/useGlobalNow', async () => {
	const {ref} = await import('vue')
	return {useGlobalNow: () => ({now: ref(new Date(2026, 11, 29, 12))})}
})
vi.mock('@/helpers/time/formatDate', () => ({formatDate: () => 'Tuesday'}))
vi.mock('@/helpers/time/deadlineText', () => ({deadlineText: () => ''}))

function plan(title: string, id: number) {
	return {data: {selected: [{id, title, project_id: 1, effort: 1}], unfit: [], conflicts: [], used: 1, done_today: 0}}
}

const i18n = createI18n({legacy: false, locale: 'en', messages: {en}})
let wrapper: VueWrapper | undefined
let client: QueryClient

function openPlan() {
	wrapper = mount(TaskPlan, {global: {
		plugins: [i18n, [VueQueryPlugin, {queryClient: client}]],
		stubs: {XButton: {template: '<button><slot /></button>'}, RouterLink: {template: '<a><slot /></a>'}},
	}})
	return wrapper
}

// The real auth store clears its query cache on an identity change, then
// publishes the new session. Keep the mounted Home component for this test.
async function switchAccount(id: number, type: AuthType = AUTH_TYPES.USER) {
	client.clear()
	fake.auth.session = {id, type}
	fake.auth.info = {id}
	fake.auth.authUser = type === AUTH_TYPES.USER
	fake.auth.isLinkShareAuth = type === AUTH_TYPES.LINK_SHARE
	fake.auth.settings.frontend_settings = {}
	await nextTick()
	await flushPromises()
}

describe('Home task plan account isolation', () => {
	beforeEach(() => {
		fake.auth = reactive({
			session: {id: 1, type: AUTH_TYPES.USER},
			info: {id: 1},
			authUser: true,
			isLinkShareAuth: false,
			settings: {frontend_settings: {}},
		})
		fake.pending = ref(false)
		fake.mutate.mockReset()
		fake.taskPlanRead.mockReset()
		fake.taskPlanRead.mockResolvedValue(plan('First account task', 1))
		client = new QueryClient({defaultOptions: {queries: {retry: false, refetchOnWindowFocus: false}}})
	})
	afterEach(() => {
		wrapper?.unmount()
		wrapper = undefined
		client.clear()
	})

	it('removes the previous account plan immediately, even when the next account has the same budget', async () => {
		const form = openPlan()
		await vi.waitFor(() => expect(form.text()).toContain('First account task'))
		let resolve!: (value: ReturnType<typeof plan>) => void
		fake.taskPlanRead.mockReturnValue(new Promise(r => {resolve = r}))
		await switchAccount(2)
		expect(form.text()).not.toContain('First account task')
		await vi.waitFor(() => expect(fake.taskPlanRead).toHaveBeenCalledTimes(2))
		resolve(plan('Second account task', 2))
		await vi.waitFor(() => expect(form.text()).toContain('Second account task'))
		expect(form.text()).not.toContain('First account task')
		expect(fake.mutate).not.toHaveBeenCalled()
	})
	it('separates a user and link share with the same numeric session ID', async () => {
		const form = openPlan()
		await vi.waitFor(() => expect(form.text()).toContain('First account task'))
		let resolve!: (value: ReturnType<typeof plan>) => void
		fake.taskPlanRead.mockReturnValue(new Promise(r => {resolve = r}))
		await switchAccount(1, AUTH_TYPES.LINK_SHARE)
		expect(form.text()).not.toContain('First account task')
		await vi.waitFor(() => expect(fake.taskPlanRead).toHaveBeenCalledTimes(2))
		resolve(plan('Link share task', 2))
		await vi.waitFor(() => expect(form.text()).toContain('Link share task'))
	})

	it('does not carry a page-local link share budget to another session', async () => {
		fake.auth.session = {id: 1, type: AUTH_TYPES.LINK_SHARE}
		fake.auth.authUser = false
		fake.auth.isLinkShareAuth = true
		const form = openPlan()
		await vi.waitFor(() => expect(form.text()).toContain('First account task'))
		await form.get('#task-plan-budget').setValue('7')
		await form.get('form').trigger('submit')
		await vi.waitFor(() => expect(fake.taskPlanRead).toHaveBeenCalledTimes(2))
		expect((form.get('#task-plan-budget').element as HTMLInputElement).value).toBe('7')
		// A refreshed token for the same session is not an account switch.
		fake.auth.session = {id: 1, type: AUTH_TYPES.LINK_SHARE}
		await nextTick()
		expect((form.get('#task-plan-budget').element as HTMLInputElement).value).toBe('7')
		await switchAccount(1, AUTH_TYPES.USER)
		expect((form.get('#task-plan-budget').element as HTMLInputElement).value).toBe('3')
		expect(fake.mutate).not.toHaveBeenCalled()
	})

	it('drops the last plan and does not fetch an anonymous plan after logout', async () => {
		const form = openPlan()
		await vi.waitFor(() => expect(form.text()).toContain('First account task'))
		client.clear()
		fake.auth.session = null
		fake.auth.info = null
		fake.auth.authUser = false
		await nextTick()
		await flushPromises()
		expect(form.text()).not.toContain('First account task')
		expect(fake.taskPlanRead).toHaveBeenCalledTimes(1)
	})

	it('keeps same-session presentation preferences local to the existing plan', async () => {
		const response = plan('First account task', 1)
		response.data.selected.push({id: 2, title: 'Another task', project_id: 1, effort: 1})
		fake.taskPlanRead.mockResolvedValue(response)
		const form = openPlan()
		await vi.waitFor(() => expect(form.text()).toContain('First account task'))
		expect(form.text()).not.toContain('Another task')
		fake.auth.settings.frontend_settings.task_support = normalizeTaskSupport({
			version: 1, presentation: 'checklist', show_effort: false,
		})
		await nextTick()
		expect(form.text()).toContain('Another task')
		expect(form.text()).not.toContain('· 1 point')
		expect(fake.taskPlanRead).toHaveBeenCalledTimes(1)
		expect(fake.mutate).not.toHaveBeenCalled()
	})

	it('does not show a cancelled previous-session response arriving late', async () => {
		let late!: (value: ReturnType<typeof plan>) => void
		fake.taskPlanRead.mockReturnValueOnce(new Promise(r => {late = r}))
		const form = openPlan()
		await vi.waitFor(() => expect(fake.taskPlanRead).toHaveBeenCalledTimes(1))
		fake.taskPlanRead.mockResolvedValue(plan('Second account task', 2))
		await switchAccount(2)
		await vi.waitFor(() => expect(form.text()).toContain('Second account task'))
		late(plan('Late first account task', 1))
		await flushPromises()
		expect(form.text()).toContain('Second account task')
		expect(form.text()).not.toContain('Late first account task')
	})

})
