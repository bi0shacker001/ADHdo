<template>
	<section>
		<XButton
			v-if="!open"
			ref="openButton"
			variant="secondary"
			@click="start"
		>
			{{ t('task.breakdown.open') }}
		</XButton>
		<template v-else>
			<h2 class="task-section-title">
				{{ t('task.breakdown.open') }}
			</h2>
			<label>
				{{ t('task.breakdown.scope') }}
				<textarea
					ref="scopeInput"
					v-model="scope"
					class="textarea"
					rows="3"
					maxlength="4000"
					:placeholder="t('task.breakdown.scopeHint')"
				/>
			</label>
			<XButton
				variant="secondary"
				@click="suggest"
			>
				{{ t('task.breakdown.suggest') }}
			</XButton>
			<ol v-if="steps.length">
				<li
					v-for="(step, index) in steps"
					:key="step.id"
				>
					<input
						v-model="step.title"
						class="input"
						:aria-label="t('task.breakdown.step', {number: index + 1})"
					>
					<XButton
						variant="secondary"
						:disabled="index === 0"
						:aria-label="t('task.breakdown.moveStepUp', {number: index + 1})"
						@click="moveUp(index)"
					>
						{{ t('task.breakdown.moveUp') }}
					</XButton>
					<XButton
						variant="secondary"
						:aria-label="t('task.breakdown.removeStep', {number: index + 1})"
						@click="steps.splice(index, 1)"
					>
						{{ t('task.breakdown.remove') }}
					</XButton>
				</li>
			</ol>
			<XButton
				variant="secondary"
				:disabled="steps.length >= MAX_EFFORT"
				@click="addStep('')"
			>
				{{ t('task.breakdown.add') }}
			</XButton>
			<div>
				<label>
					{{ t('task.breakdown.total') }}
					<input
						v-model.number="budget"
						class="input"
						type="number"
						:min="MIN_EFFORT"
						:max="MAX_EFFORT"
						step="1"
					>
				</label>
				<XButton
					variant="secondary"
					@click="estimateVisible = true"
				>
					{{ t('task.breakdown.estimate') }}
				</XButton>
				<div v-if="estimateVisible">
					<p>
						{{ t('task.breakdown.estimateResult', {effort: estimate.effort, confidence: t(`task.breakdown.${estimate.confidence}`)}) }}
						{{ t('task.breakdown.assumptions', {steps: estimate.stepCount, points: estimate.detailPoints}) }}
						{{ estimate.missingContext ? t('task.breakdown.missingContext') : t('task.breakdown.unknowns') }}
					</p>
					<XButton
						variant="secondary"
						@click="budget = estimate.effort"
					>
						{{ t('task.breakdown.useEstimate') }}
					</XButton>
				</div>
			</div>
			<div aria-live="polite">
				<p v-if="capacityReached">
					{{ t('task.breakdown.capacity') }}
				</p>
				<p v-if="hasLongStep">
					{{ t('task.breakdown.longStep', {limit: MAX_STEP_TITLE}) }}
				</p>
				<p v-if="budget !== '' && validBudget === null">
					{{ t('task.breakdown.invalidTotal') }}
				</p>
				<p v-if="validBudget && steps.length && split.effort === null">
					{{ steps.length > validBudget ? t('task.breakdown.insufficient') : t('task.breakdown.nondivisible') }}
					{{ t('task.breakdown.countChoices', {counts: split.counts.join(', ')}) }}
				</p>
				<XButton
					v-for="choice in budgetChoices"
					:key="choice"
					variant="secondary"
					@click="budget = choice"
				>
					{{ t('task.breakdown.setBudget', {choice}) }}
				</XButton>
				<p v-if="readyStep">
					<strong>{{ t('task.breakdown.ready') }}</strong>
					{{ t('task.breakdown.readyStep', {step: readyStep, effort: split.effort}) }}
				</p>
			</div>
			<p>{{ t('task.breakdown.previewOnly') }}</p>
			<XButton
				variant="secondary"
				@click="cancel"
			>
				{{ t('misc.cancel') }}
			</XButton>
		</template>
	</section>
</template>

<script setup lang="ts">
import {computed, nextTick, ref} from 'vue'
import {useI18n} from 'vue-i18n'

import XButton from '@/components/input/Button.vue'
import {
	equalEffortSplit,
	estimateBreakdownEffort,
	MAX_EFFORT,
	MAX_STEP_TITLE,
	MIN_EFFORT,
	stepsFromDescription,
	stepsFromScope,
} from './taskBreakdown'

const props = defineProps<{title: string, description: string}>()
const {t} = useI18n()
const open = ref(false)
const openButton = ref<InstanceType<typeof XButton> | null>(null)
const scopeInput = ref<HTMLTextAreaElement | null>(null)
const scope = ref('')
const steps = ref<{id: number, title: string}[]>([])
const budget = ref<number | ''>('')
const estimateVisible = ref(false)
const capacityReached = ref(false)
let nextStepId = 0

const validBudget = computed(() => typeof budget.value === 'number' && Number.isInteger(budget.value)
	&& budget.value >= MIN_EFFORT && budget.value <= MAX_EFFORT ? budget.value : null)
const split = computed(() => equalEffortSplit(validBudget.value, steps.value.length))
const budgetChoices = computed(() => {
	const total = validBudget.value
	if (total === null || split.value.effort !== null) {
		return []
	}
	return [
		split.value.budgets.filter(choice => choice < total).at(-1),
		split.value.budgets.find(choice => choice > total),
	].filter(choice => choice !== undefined)
})
const estimate = computed(() => estimateBreakdownEffort(
	props.title,
	props.description,
	scope.value,
	steps.value.filter(step => step.title.trim()).length,
))
const hasLongStep = computed(() => steps.value.some(step => [...step.title.trim()].length > MAX_STEP_TITLE))
const readyStep = computed(() => {
	if (split.value.effort === null || hasLongStep.value || steps.value.some(step => !step.title.trim())) {
		return ''
	}
	return steps.value[0]?.title.trim()
})

function addStep(title: string) {
	steps.value.push({id: nextStepId++, title})
}

function moveUp(index: number) {
	const step = steps.value[index]
	if (step && index > 0) {
		steps.value.splice(index, 1)
		steps.value.splice(index - 1, 0, step)
	}
}

async function start() {
	const source = stepsFromDescription(props.description)
	capacityReached.value = source.length > MAX_EFFORT
	source.slice(0, MAX_EFFORT).forEach(addStep)
	open.value = true
	await nextTick()
	scopeInput.value?.focus()
}

function suggest() {
	const source = stepsFromScope(scope.value)
	if (source.length) {
		const newSteps = [...new Set(source)].filter(title => !steps.value.some(step => step.title === title))
		const space = MAX_EFFORT - steps.value.length
		capacityReached.value = newSteps.length > space
		newSteps.slice(0, space).forEach(addStep)
	} else if (!steps.value.length) {
		addStep(t('task.breakdown.clarify'))
	}
}

async function cancel() {
	open.value = false
	scope.value = ''
	steps.value = []
	budget.value = ''
	estimateVisible.value = false
	capacityReached.value = false
	await nextTick()
	openButton.value?.$el?.focus()
}
</script>
