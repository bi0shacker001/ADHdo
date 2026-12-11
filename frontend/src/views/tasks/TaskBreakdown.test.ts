import {enableAutoUnmount, mount} from '@vue/test-utils'
import {afterEach, describe, expect, it} from 'vitest'
import {VueQueryPlugin} from '@tanstack/vue-query'
import {createI18n} from 'vue-i18n'

import en from '@/i18n/lang/en.json'
import TaskBreakdown from './TaskBreakdown.vue'
import {estimateBreakdownEffort, estimateStepDifficulty, stepsFromDescription} from './taskBreakdown'

enableAutoUnmount(afterEach)

describe('breakdown rules', () => {
	it('distinguishes sparse context and flags over-day work', () => {
		expect(estimateBreakdownEffort('Taxes', '', '', 0)).toMatchObject({effort: 2, confidence: 'low', missingContext: true})
		expect(estimateBreakdownEffort('Taxes', '<p>Last year</p>', 'Include receipts', 12)).toMatchObject({effort: null, missingContext: false})
	})

	it('estimates each step from its own work and conditions', () => {
		expect(estimateStepDifficulty('Wipe the entry shelf', '').effort).toBe(2)
		expect(estimateStepDifficulty('Scrub the shower', 'Dried-on residue').effort).toBe(10)
		expect(estimateStepDifficulty('Bathroom', '')).toEqual({effort: 3, signals: []})
		expect(estimateStepDifficulty('Paint the room', 'It takes the entire day to finish at my good-day pace').effort).toBe(20)
		expect(estimateStepDifficulty('Paint the house', 'Takes several days').effort).toBeNull()
		expect(estimateStepDifficulty('Paint the house', 'Takes 10 days').effort).toBeNull()
		expect(estimateStepDifficulty('Paint the house', 'Takes two weeks').effort).toBeNull()
		expect(estimateStepDifficulty('Quick wipe', 'Exhausting').effort).toBe(2)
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

	it('suggests uneven scores and updates the live group total after overrides and removals', async () => {
		const description = '<ol><li>Wipe the entry shelf</li><li>Kitchen</li><li>Scrub the shower</li><li>Deep clean all bedrooms</li></ol>'
		const {wrapper, click} = screen(description)
		await click('Too big')
		const inputs = () => wrapper.findAll('input').filter(input => input.element.type === 'number')
		expect(inputs().map(input => Number(input.element.value))).toEqual([2, 3, 6, 8])
		expect(wrapper.text()).toContain('Details are sparse')
		await click('Estimate original task')
		expect(wrapper.text()).toContain('Original task estimate: 10 out of 20')

		await wrapper.get('input[aria-label="Conditions for step 3"]').setValue('Dried-on residue')
		expect(inputs().map(input => Number(input.element.value))).toEqual([2, 3, 10, 8])
		expect(wrapper.text()).toContain('Parent effort from steps: 23 points')
		await inputs()[1]!.setValue('7')
		expect(wrapper.text()).toContain('Parent effort from steps: 27 points')
		expect(wrapper.text()).toContain('Original task estimate: 10 out of 20')
		expect(wrapper.get('[aria-live]').text()).toContain('Wipe the entry shelf · 2 effort')

		await wrapper.get('button[aria-label="Remove step 1"]').trigger('click')
		expect(wrapper.text()).toContain('Parent effort from steps: 25 points')
		expect(wrapper.get('[aria-live]').text()).toContain('Kitchen · 7 effort')
	})

	it('drafts an editable first action from plain scope without replacing explicit steps', async () => {
		const {wrapper, click} = screen()
		await click('Too big')
		await wrapper.get('textarea').setValue('Clean downstairs after guests, only 10 minutes')
		await click('Suggest steps')
		const first = wrapper.get<HTMLInputElement>('input[aria-label="Step 1"]')
		expect(first.element.value).toBe('Put away three things from one surface (downstairs).')
		await first.setValue('Put away three things on the entry table')
		await wrapper.get('textarea').setValue('- Wipe the entry table')
		await click('Suggest steps')
		expect(first.element.value).toBe('Put away three things on the entry table')
		expect(wrapper.get<HTMLInputElement>('input[aria-label="Step 2"]').element.value).toBe('Wipe the entry table')
	})

	it('offers further breakdown for a step beyond a good day', async () => {
		const {wrapper, click} = screen('<ol><li>Paint the whole house</li></ol>')
		await click('Too big')
		await wrapper.get('input[aria-label="Conditions for step 1"]').setValue('Takes several days')
		expect(wrapper.text()).toContain('20 points means this task would take you the entire day to finish even if you maintained your own good-day pace the whole day.')
		expect(wrapper.text()).toContain('Break it into smaller actions.')
		expect(wrapper.get<HTMLInputElement>('input[type="number"]').element.value).toBe('')
		expect(wrapper.text()).not.toContain('Ready first')
	})

	it('lets steps wait for earlier steps only when asked, and drops a wait when the order changes', async () => {
		const {wrapper, click} = screen('<ol><li>Find receipts</li><li>Sort receipts</li></ol>')
		await click('Too big')
		const steps = () => wrapper.findAll('ol > li')
		expect(steps()[0]!.find('details').exists()).toBe(false)
		expect(steps()[1]!.find('input[type="checkbox"]').element).toHaveProperty('checked', false)
		await steps()[1]!.get('input[type="checkbox"]').setValue(true)
		expect(steps()[1]!.get('summary').text()).toContain('(step 1)')
		await wrapper.get('button[aria-label="Move step 2 up"]').trigger('click')
		expect(steps()[1]!.get('summary').text()).not.toContain('(step')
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
		expect(wrapper.get<HTMLInputElement>('input[type="number"]').element.value).toBe('3')
		await wrapper.get('input[type="number"]').setValue('5')
		await wrapper.get('textarea').setValue('A private scope note')
		await click('Cancel')
		await click('Too big')
		expect(wrapper.get('textarea').element.value).toBe('')
		expect(wrapper.find('input[type="number"]').exists()).toBe(false)
		expect(wrapper.find('li').exists()).toBe(false)
		expect(wrapper.text()).not.toContain('Confidence:')
	})
})
