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
import {removeToken, saveToken} from '@/helpers/auth'
import {normalizeTaskSupport} from '@/helpers/taskSupport'
import TaskSupportSettings from './TaskSupportSettings.vue'
import en from '@/i18n/lang/en.json'

const sdk = vi.hoisted(() => ({
	patchUserSettingsRead: vi.fn(),
	userShow: vi.fn(),
}))
vi.mock('@/client/generated', async importOriginal => ({
	...await importOriginal<typeof import('@/client/generated')>(),
	...sdk,
}))
vi.mock('@/message', () => ({success: vi.fn(), error: vi.fn()}))

const i18n = createI18n({legacy: false, locale: 'en', messages: {en}})
let wrapper: VueWrapper | undefined

async function openSettings() {
	const router = createRouter({
		history: createMemoryHistory(),
		routes: [{path: '/user/settings/task-support', component: TaskSupportSettings}],
	})
	await router.push('/user/settings/task-support')
	await router.isReady()
	return mount(TaskSupportSettings, {
		global: {
			plugins: [i18n, router, [VueQueryPlugin, {queryClient}]],
			stubs: {XButton: {template: '<button><slot /></button>'}},
		},
	})
}

function seedAccount(id: number, frontendSettings: Record<string, unknown> = {}) {
	saveToken(`header.${btoa(JSON.stringify({id, type: AUTH_TYPES.USER}))}.signature`, false)
	useAuthStore().setSession({id, type: AUTH_TYPES.USER, exp: 0})
	const data = {
		id,
		username: `user${id}`,
		is_local_user: true,
		settings: {frontend_settings: frontendSettings},
	}
	sdk.userShow.mockResolvedValue({data})
	queryClient.setQueryData(accountKeys.user(id), data)
}

describe('Task support settings', () => {
	beforeEach(() => {
		vi.clearAllMocks()
		queryClient.clear()
		setActivePinia(createPinia())
		removeToken()
	})
	afterEach(() => {
		wrapper?.unmount()
		wrapper = undefined
	})

	it('does not create a profile by visiting or answering before saving', async () => {
		seedAccount(1)
		wrapper = await openSettings()
		await flushPromises()
		await wrapper.get('#task-support-starting').setValue('harder')
		expect(wrapper.text()).toContain('Try one next action')
		expect(sdk.patchUserSettingsRead).not.toHaveBeenCalled()
		expect((wrapper.get('#task-support-presentation').element as HTMLSelectElement).value).toBe('next')
	})

	it('writes only its profile and clears that key through the existing account PATCH', async () => {
		const profile = normalizeTaskSupport({version: 1, starting: 'harder', presentation: 'checklist', show_effort: false})
		seedAccount(1, {effort_budgets: {'1': 4}, task_support: profile})
		sdk.patchUserSettingsRead.mockImplementation(async ({body}) => {
			const hasProfile = body.frontend_settings.task_support !== null
			sdk.userShow.mockResolvedValue({
				data: {
					id: 1, username: 'user1', is_local_user: true,
					settings: {
						frontend_settings: {
							effort_budgets: {'1': 4},
							...(hasProfile ? {task_support: body.frontend_settings.task_support} : {}),
						},
					},
				},
			})
			return {data: {}, response: {status: 200}}
		})
		wrapper = await openSettings()
		await flushPromises()
		await wrapper.get('#task-support-estimating').setValue('easier')
		await wrapper.get('form').trigger('submit')
		await flushPromises()
		expect(sdk.patchUserSettingsRead.mock.calls[0][0].body).toEqual({
			frontend_settings: {task_support: {...profile, estimating: 'easier'}},
		})
		expect(wrapper.text()).toContain('Task preferences saved.')

		await wrapper.get('button[type="button"]').trigger('click')
		await flushPromises()
		expect(sdk.patchUserSettingsRead.mock.calls[1][0].body).toEqual({
			frontend_settings: {task_support: null},
		})
		expect(wrapper.text()).toContain('Task preferences cleared.')
		expect((wrapper.get('#task-support-starting').element as HTMLSelectElement).value).toBe('unanswered')
		expect((wrapper.get('#task-support-presentation').element as HTMLSelectElement).value).toBe('next')
		expect(useAuthStore().settings.frontend_settings.effort_budgets).toEqual({'1': 4})
	})

	it('discards unsaved previous-account answers on an account switch', async () => {
		seedAccount(1)
		wrapper = await openSettings()
		await flushPromises()
		await wrapper.get('#task-support-starting').setValue('harder')
		seedAccount(2)
		await flushPromises()
		expect((wrapper.get('#task-support-starting').element as HTMLSelectElement).value).toBe('unanswered')
		expect(sdk.patchUserSettingsRead).not.toHaveBeenCalled()
	})
})
