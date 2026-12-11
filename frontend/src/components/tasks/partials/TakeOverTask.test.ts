import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {QueryClient, VueQueryPlugin} from '@tanstack/vue-query'
import {enableAutoUnmount, flushPromises, mount} from '@vue/test-utils'
import {createI18n} from 'vue-i18n'

const sdk = vi.hoisted(() => ({
	taskAssigneesCreate: vi.fn(async () => ({data: {}})),
	taskAssigneesDelete: vi.fn(async () => ({data: {}})),
	taskCommentsCreate: vi.fn(async () => ({data: {id: 1, comment: ''}})),
}))
vi.mock('@/client/generated', () => sdk)
vi.mock('@/message', () => ({error: vi.fn(), success: vi.fn()}))
const auth = vi.hoisted(() => ({authUser: true, info: {id: 1, username: 'me', name: 'Me'} as {id: number, username: string, name: string} | null}))
vi.mock('@/stores/auth', () => ({useAuthStore: () => auth}))

import en from '@/i18n/lang/en.json'
import TakeOverTask from './TakeOverTask.vue'

enableAutoUnmount(afterEach)

const partner = {id: 2, username: 'sam', name: 'Sam'}

function screen(assignees: Array<{id: number, username: string, name: string}>) {
	return mount(TakeOverTask, {
		props: {taskId: 7, assignees},
		global: {
			plugins: [[VueQueryPlugin, {queryClient: new QueryClient()}], createI18n({legacy: false, locale: 'en', messages: {en}})],
			stubs: {XButton: {template: '<button type="button"><slot /></button>'}},
		},
	})
}

async function click(wrapper: ReturnType<typeof screen>, label: string) {
	const button = wrapper.findAll('button').find(button => button.text() === label)
	expect(button, label).toBeDefined()
	await button!.trigger('click')
}

describe('taking over a task', () => {
	beforeEach(() => {
		vi.clearAllMocks()
		auth.authUser = true
		auth.info = {id: 1, username: 'me', name: 'Me'}
	})

	it('is offered only when someone else has the task', () => {
		expect(screen([]).text()).toBe('')
		expect(screen([{id: 1, username: 'me', name: 'Me'}, partner]).text()).toBe('')
		expect(screen([partner]).text()).toContain('Take this over')
		auth.authUser = false
		expect(screen([partner]).text()).toBe('')
	})

	it('adds you, removes the others and leaves the note as a comment', async () => {
		const wrapper = screen([partner])
		await click(wrapper, 'Take this over')
		expect(wrapper.text()).toContain('no longer shows in the plan for Sam')
		await wrapper.get('textarea').setValue('I have time <today>\nThanks')
		await click(wrapper, 'Take it over')
		await flushPromises()

		expect(sdk.taskAssigneesCreate).toHaveBeenCalledWith({path: {task: 7}, body: {user_id: 1}})
		expect(sdk.taskAssigneesDelete).toHaveBeenCalledWith({path: {task: 7, user: 2}})
		expect(sdk.taskCommentsCreate).toHaveBeenCalledWith({path: {task: 7}, body: {comment: '<p>I have time &lt;today&gt;</p><p>Thanks</p>'}})
		expect(sdk.taskAssigneesCreate.mock.invocationCallOrder[0]).toBeLessThan(sdk.taskAssigneesDelete.mock.invocationCallOrder[0]!)
		expect(wrapper.emitted('takenOver')?.[0]?.[0]).toMatchObject([{id: 1}])
	})

	it('skips the comment without a note and keeps the others if adding you fails', async () => {
		const wrapper = screen([partner])
		await click(wrapper, 'Take this over')
		await click(wrapper, 'Take it over')
		await flushPromises()
		expect(sdk.taskCommentsCreate).not.toHaveBeenCalled()

		sdk.taskAssigneesCreate.mockRejectedValueOnce(new Error('denied'))
		const failing = screen([partner])
		await click(failing, 'Take this over')
		await click(failing, 'Take it over')
		await flushPromises()
		expect(sdk.taskAssigneesDelete).toHaveBeenCalledTimes(1)
		expect(failing.text()).toContain('could not be taken over')
	})
})
