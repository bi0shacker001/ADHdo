import {enableAutoUnmount, mount} from '@vue/test-utils'
import {afterEach, describe, expect, it} from 'vitest'
import {createI18n} from 'vue-i18n'

import en from '@/i18n/lang/en.json'
import TaskBreakdown from './TaskBreakdown.vue'
import {equalEffortSplit, estimateBreakdownEffort, stepsFromDescription} from './taskBreakdown'

enableAutoUnmount(afterEach)

describe('breakdown rules', () => {
	it('only splits whole points while preserving the selected total', () => {
		expect(equalEffortSplit(6, 3).effort).toBe(2)
		expect(equalEffortSplit(5, 3)).toEqual({effort: null, budgets: [3, 6, 9, 12, 15, 18], counts: [1, 5]})
		expect(equalEffortSplit(2, 3).effort).toBeNull()
		expect(equalEffortSplit(20, 20).effort).toBe(1)
		expect(equalEffortSplit(3.5, 2).effort).toBeNull()
		expect(equalEffortSplit(20, 0).effort).toBeNull()
	})

	it('distinguishes sparse context and caps estimates at 20', () => {
		expect(estimateBreakdownEffort('Taxes', '', '', 0)).toMatchObject({effort: 2, confidence: 'low', missingContext: true})
		expect(estimateBreakdownEffort('Taxes', '<p>Last year</p>', 'Include receipts', 12)).toMatchObject({effort: 20, missingContext: false})
	})

	it('takes list items in order and skips completed checklist entries', () => {
		expect(stepsFromDescription('<ul><li data-checked="true">Done</li><li>Find receipts<ul><li>Check inbox</li></ul></li><li>Sort</li></ul>'))
			.toEqual(['Find receipts', 'Check inbox', 'Sort'])
	})
})

describe('inline breakdown draft', () => {
	function screen(description = '') {
		const wrapper = mount(TaskBreakdown, {
			props: {title: 'Taxes', description},
			global: {plugins: [createI18n({legacy: false, locale: 'en', messages: {en}})]},
		})
		return {
			wrapper,
			async click(label: string) {
				const button = wrapper.findAll('button').find(button => button.text() === label)
				expect(button, label).toBeDefined()
				await button!.trigger('click')
			},
		}
	}

	it('explains insufficient and nondivisible totals and previews only the ready step', async () => {
		const {wrapper, click} = screen('<ol><li>Find receipts</li><li>Sort receipts</li><li>File receipts</li></ol>')
		await click('Too big')
		const budget = wrapper.get('input[type="number"]')
		await budget.setValue('2')
		expect(wrapper.text()).toContain('less than one point per step')
		await budget.setValue('5')
		expect(wrapper.text()).toContain('one of these step counts: 1, 5')
		expect(wrapper.text()).not.toContain('Ready first')
		await click('Set total to 6')
		expect(wrapper.get('[aria-live]').text()).toContain('Find receipts · 2 effort')
		expect(wrapper.get('[aria-live]').text()).not.toContain('Sort receipts')
	})

	it('provides a clarification step, keeps effort optional, and clears a canceled proposal', async () => {
		const {wrapper, click} = screen()
		await click('Too big')
		await click('Suggest steps')
		expect(wrapper.get<HTMLInputElement>('li input').element.value).toContain('Write down the outcome')
		await click('Estimate effort')
		expect(wrapper.text()).toContain('Confidence: low')
		expect(wrapper.get<HTMLInputElement>('input[type="number"]').element.value).toBe('')
		await click('Use estimate')
		await wrapper.get('textarea').setValue('A private scope note')
		await click('Cancel')
		await click('Too big')
		expect(wrapper.get('textarea').element.value).toBe('')
		expect(wrapper.get<HTMLInputElement>('input[type="number"]').element.value).toBe('')
		expect(wrapper.find('li').exists()).toBe(false)
		expect(wrapper.text()).not.toContain('Confidence:')
	})
})
