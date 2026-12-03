import {enableAutoUnmount, mount} from '@vue/test-utils'
import {afterEach, describe, expect, it} from 'vitest'
import {VueQueryPlugin} from '@tanstack/vue-query'
import {createI18n} from 'vue-i18n'

import en from '@/i18n/lang/en.json'
import TaskBreakdown from './TaskBreakdown.vue'
import {estimateBreakdownEffort, stepsFromDescription} from './taskBreakdown'

enableAutoUnmount(afterEach)

describe('breakdown rules', () => {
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
			global: {plugins: [VueQueryPlugin, createI18n({legacy: false, locale: 'en', messages: {en}})]},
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

	it('uses an independent estimate for each step and updates a parent rollup above 20', async () => {
		const description = '<p>' + 'scope '.repeat(40) + '</p><ol><li>Find receipts</li><li>Sort receipts</li><li>File receipts</li><li>Submit return</li></ol>'
		const {wrapper, click} = screen(description)
		await click('Too big')
		const effort = wrapper.get<HTMLInputElement>('input[type="number"]')
		await click('Estimate original task')
		expect(wrapper.text()).toContain('Original task estimate: 12 out of 20')
		await effort.setValue('5')
		expect(wrapper.text()).toContain('Parent effort from steps: 20 points')
		expect(wrapper.get('[aria-live]').text()).toContain('Find receipts · 5 effort')
		expect(wrapper.get('[aria-live]').text()).not.toContain('Sort receipts')

		await click('Add step')
		await wrapper.get('input[aria-label="Step 5"]').setValue('Check payment')
		expect(wrapper.text()).toContain('Parent effort from steps: 25 points')
		expect(wrapper.text()).toContain('Original task estimate: 12 out of 20')
		await wrapper.get('button[aria-label="Remove step 5"]').trigger('click')
		expect(wrapper.text()).toContain('Parent effort from steps: 20 points')
	})

	it('validates the estimate for each step', async () => {
		const {wrapper, click} = screen('<ol><li>Find receipts</li></ol>')
		await click('Too big')
		const effort = wrapper.get('input[type="number"]')
		for (const invalid of ['0', '21', '2.5']) {
			await effort.setValue(invalid)
			expect(wrapper.text()).toContain('Enter a whole number from 1 to 20 for each step.')
			expect(wrapper.text()).not.toContain('Ready first')
		}
	})

	it('provides a clarification step, keeps effort optional, and clears a canceled proposal', async () => {
		const {wrapper, click} = screen()
		await click('Too big')
		await click('Suggest steps')
		expect(wrapper.get<HTMLInputElement>('li input').element.value).toContain('Write down the outcome')
		await click('Estimate original task')
		expect(wrapper.text()).toContain('Confidence: low')
		expect(wrapper.get<HTMLInputElement>('input[type="number"]').element.value).toBe('2')
		await wrapper.get('input[type="number"]').setValue('5')
		await wrapper.get('textarea').setValue('A private scope note')
		await click('Cancel')
		await click('Too big')
		expect(wrapper.get('textarea').element.value).toBe('')
		expect(wrapper.get<HTMLInputElement>('input[type="number"]').element.value).toBe('2')
		expect(wrapper.find('li').exists()).toBe(false)
		expect(wrapper.text()).not.toContain('Confidence:')
	})
})
