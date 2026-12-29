import {describe, it, expect, beforeEach, afterEach, vi} from 'vitest'
import {mount, type VueWrapper} from '@vue/test-utils'
import {nextTick, reactive, ref, type Ref} from 'vue'
import {createI18n} from 'vue-i18n'
import {AUTH_TYPES} from '@/constants/auth'
import {normalizeTaskSupport, type TaskSupportProfile} from '@/helpers/taskSupport'
import TaskSupportSettings from './TaskSupportSettings.vue'
import en from '@/i18n/lang/en.json'

type TestAccount = {
	session: {id: number, type: typeof AUTH_TYPES.USER}
	currentAccount: {id: number}
	isLinkShareAuth: boolean
	settings: {frontend_settings: {task_support?: TaskSupportProfile | null}}
}

const fake = vi.hoisted(() => ({
	mutate: vi.fn(),
	auth: undefined as unknown as TestAccount,
	pending: undefined as unknown as Ref<boolean>,
}))
vi.mock('@/stores/auth', () => ({useAuthStore: () => fake.auth}))
vi.mock('@/composables/useTitle', () => ({useTitle: vi.fn()}))
vi.mock('@/client/queries/account', () => ({
	useUpdateFrontendSettingsMutation: () => ({mutate: fake.mutate, isPending: fake.pending}),
}))
vi.mock('@/components/input/Button.vue', async () => {
	const {defineComponent, h} = await import('vue')
	return {default: defineComponent({
		setup(_, {attrs, slots}) {
			return () => h('button', attrs, slots.default?.())
		},
	})}
})

const i18n = createI18n({legacy: false, locale: 'en', messages: {en}})
let wrapper: VueWrapper | undefined

function profile(overrides: Partial<TaskSupportProfile> = {}) {
	return normalizeTaskSupport({version: 1, ...overrides})
}

function openForm(initial?: TaskSupportProfile) {
	fake.auth.settings.frontend_settings.task_support = initial
	wrapper = mount(TaskSupportSettings, {global: {plugins: [i18n]}})
	return wrapper
}

function selection(field: string) {
	return (wrapper!.get(`#task-support-${field}`).element as HTMLSelectElement).value
}

async function refresh(value?: TaskSupportProfile | null) {
	fake.auth.settings.frontend_settings.task_support = value
	await nextTick()
}

describe('task support account refresh', () => {
	beforeEach(() => {
		fake.auth = reactive({
			session: {id: 1, type: AUTH_TYPES.USER},
			currentAccount: {id: 1},
			isLinkShareAuth: false,
			settings: {frontend_settings: {}},
		})
		fake.pending = ref(false)
		fake.mutate.mockReset()
	})
	afterEach(() => {
		wrapper?.unmount()
		wrapper = undefined
	})

	it('hydrates a pristine mounted form from a later account response without saving', async () => {
		openForm()
		await refresh(profile({starting: 'harder', estimating: 'easier', presentation: 'checklist', show_effort: false}))
		expect(selection('starting')).toBe('harder')
		expect(selection('estimating')).toBe('easier')
		expect(selection('presentation')).toBe('checklist')
		expect((wrapper!.get('input[type="checkbox"]').element as HTMLInputElement).checked).toBe(false)
		expect(fake.mutate).not.toHaveBeenCalled()
	})

	it('keeps explicitly edited fields and refreshes fields not touched by the user', async () => {
		const form = openForm(profile())
		await form.get('#task-support-starting').setValue('harder')
		await refresh(profile({starting: 'easier', estimating: 'easier', presentation: 'checklist'}))
		expect(selection('starting')).toBe('harder')
		expect(selection('estimating')).toBe('easier')
		expect(selection('presentation')).toBe('checklist')
		await form.get('form').trigger('submit')
		expect(fake.mutate.mock.calls[0][0]).toEqual({
			id: 1, type: AUTH_TYPES.USER,
			frontendSettings: {task_support: profile({starting: 'harder', estimating: 'easier', presentation: 'checklist'})},
		})
	})

	it('does not carry unsaved answers to another account', async () => {
		const form = openForm(profile())
		await form.get('#task-support-starting').setValue('harder')
		fake.auth.session = {id: 2, type: AUTH_TYPES.USER}
		fake.auth.currentAccount = {id: 2}
		await refresh(profile({starting: 'easier', presentation: 'checklist'}))
		expect(selection('starting')).toBe('easier')
		expect(selection('presentation')).toBe('checklist')
		expect(fake.mutate).not.toHaveBeenCalled()
	})

	it('treats a successful write as the new baseline for later refreshes', async () => {
		const form = openForm(profile())
		await form.get('#task-support-starting').setValue('harder')
		await form.get('form').trigger('submit')
		const [input, callbacks] = fake.mutate.mock.calls[0]
		fake.pending.value = true
		await refresh(input.frontendSettings.task_support)
		callbacks.onSuccess()
		fake.pending.value = false
		await nextTick()
		await refresh(profile({starting: 'easier', presentation: 'checklist'}))
		expect(selection('starting')).toBe('easier')
		expect(selection('presentation')).toBe('checklist')
		expect(fake.mutate).toHaveBeenCalledTimes(1)
	})

	it('clears the draft and resets the baseline after a successful reset', async () => {
		const form = openForm(profile({starting: 'harder', presentation: 'checklist'}))
		await form.get('#task-support-estimating').setValue('easier')
		await form.get('button[type="button"]').trigger('click')
		const [input, callbacks] = fake.mutate.mock.calls[0]
		expect(input.frontendSettings).toEqual({task_support: null})
		fake.pending.value = true
		await refresh(null)
		callbacks.onSuccess()
		fake.pending.value = false
		await nextTick()
		expect(selection('starting')).toBe('unanswered')
		expect(selection('estimating')).toBe('unanswered')
		await refresh(profile({estimating: 'harder'}))
		expect(selection('estimating')).toBe('harder')
	})

	it('retains unsaved changes when an optimistic write is rolled back', async () => {
		const initial = profile({presentation: 'next'})
		const form = openForm(initial)
		await form.get('#task-support-starting').setValue('harder')
		await form.get('form').trigger('submit')
		const submitted = fake.mutate.mock.calls[0][0].frontendSettings.task_support
		fake.pending.value = true
		await refresh(submitted)
		await refresh(initial)
		fake.pending.value = false
		await nextTick()
		expect(selection('starting')).toBe('harder')
		expect(selection('presentation')).toBe('next')
	})
})
