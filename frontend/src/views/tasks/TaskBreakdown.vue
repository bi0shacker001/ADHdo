<template>
	<section>
		<p v-if="summary?.has_steps">
			{{ t('task.breakdown.parentEffort', {effort: summary.effort}) }}
		</p>
		<XButton
			v-if="!open && !summary?.has_steps && canWrite"
			ref="openButton"
			variant="secondary"
			@click="start"
		>
			{{ t('task.breakdown.open') }}
		</XButton>
		<template v-else-if="open">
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
					<input
						v-if="taskId"
						v-model.number="step.effort"
						class="input"
						type="number"
						:min="MIN_EFFORT"
						:max="MAX_EFFORT"
						:aria-label="t('task.breakdown.effortForStep', {number: index + 1})"
						:placeholder="String(validStepEffort ?? '')"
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
				:disabled="steps.length >= MAX_BREAKDOWN_STEPS"
				@click="addStep('')"
			>
				{{ t('task.breakdown.add') }}
			</XButton>
			<div>
				<label>
					{{ t('task.breakdown.stepEffort') }}
					<input
						v-model.number="stepEffort"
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
				</div>
			</div>
			<div aria-live="polite">
				<p v-if="capacityReached">
					{{ t('task.breakdown.capacity', {limit: MAX_BREAKDOWN_STEPS}) }}
				</p>
				<p v-if="hasLongStep">
					{{ t('task.breakdown.longStep', {limit: MAX_STEP_TITLE}) }}
				</p>
				<p v-if="hasInvalidEffort">
					{{ t('task.breakdown.invalidStepEffort') }}
				</p>
				<template v-if="readyStep">
					<p>{{ t('task.breakdown.parentEffort', {effort: parentEffort}) }}</p>
					<p>
						<strong>{{ t('task.breakdown.ready') }}</strong>
						{{ t('task.breakdown.readyStep', {step: readyStep, effort: effortFor(steps[0]?.effort)}) }}
					</p>
				</template>
			</div>
			<XButton
				v-if="taskId"
				:disabled="!readyStep || !canWrite || saving"
				:loading="saving"
				@click="save"
			>
				{{ t('task.breakdown.save') }}
			</XButton>
			<XButton
				variant="secondary"
				:disabled="saving"
				@click="cancel"
			>
				{{ t('misc.cancel') }}
			</XButton>
		</template>
	</section>
</template>

<script setup lang="ts">
import {computed, nextTick, ref} from 'vue'
import {useMutation, useQuery} from '@tanstack/vue-query'
import {saveTaskBreakdownOptions, taskBreakdownQuery} from '@/client/queries/taskBreakdown'
import {useI18n} from 'vue-i18n'

import XButton from '@/components/input/Button.vue'
import {
	DEFAULT_STEP_EFFORT,
	estimateBreakdownEffort,
	MAX_BREAKDOWN_STEPS,
	MAX_EFFORT,
	MAX_STEP_TITLE,
	MIN_EFFORT,
	stepsFromDescription,
	stepsFromScope,
} from './taskBreakdown'

const props = withDefaults(defineProps<{title: string, description: string, taskId?: number, canWrite?: boolean}>(), {
	canWrite: true,
})
const {data: summary} = useQuery(computed(() => taskBreakdownQuery(props.taskId ?? 0, !!props.taskId)))
const {mutateAsync, isPending: saving} = useMutation(saveTaskBreakdownOptions())
const {t} = useI18n()
const open = ref(false)
const openButton = ref<InstanceType<typeof XButton> | null>(null)
const scopeInput = ref<HTMLTextAreaElement | null>(null)
const scope = ref('')
const steps = ref<{id: number, title: string, effort?: number | ''}[]>([])
const stepEffort = ref<number | ''>(DEFAULT_STEP_EFFORT)
const estimateVisible = ref(false)
const capacityReached = ref(false)
let nextStepId = 0

const validStepEffort = computed(() => {
	const effort = stepEffort.value
	return typeof effort === 'number' && Number.isInteger(effort)
		&& effort >= MIN_EFFORT && effort <= MAX_EFFORT ? effort : null
})
function effortFor(override?: number | '') {
	return override === '' || override === undefined ? validStepEffort.value : override
}

const parentEffort = computed(() => steps.value.reduce((total, step) => total + (effortFor(step.effort) ?? 0), 0))
const estimate = computed(() => estimateBreakdownEffort(
	props.title,
	props.description,
	scope.value,
	new Set([...stepsFromDescription(props.description), ...stepsFromScope(scope.value)]).size,
))
const hasLongStep = computed(() => steps.value.some(step => [...step.title.trim()].length > MAX_STEP_TITLE))
const hasInvalidEffort = computed(() => steps.value.some(step => {
	const effort = effortFor(step.effort)
	return effort === null || !Number.isInteger(effort) || effort < MIN_EFFORT || effort > MAX_EFFORT
}))
const readyStep = computed(() => {
	if (hasLongStep.value || hasInvalidEffort.value || steps.value.some(step => !step.title.trim())) {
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
	capacityReached.value = source.length > MAX_BREAKDOWN_STEPS
	source.slice(0, MAX_BREAKDOWN_STEPS).forEach(addStep)
	open.value = true
	await nextTick()
	scopeInput.value?.focus()
}

function suggest() {
	const source = stepsFromScope(scope.value)
	if (source.length) {
		const newSteps = [...new Set(source)].filter(title => !steps.value.some(step => step.title === title))
		const space = MAX_BREAKDOWN_STEPS - steps.value.length
		capacityReached.value = newSteps.length > space
		newSteps.slice(0, space).forEach(addStep)
	} else if (!steps.value.length) {
		addStep(t('task.breakdown.clarify'))
	}
}

async function save() {
	if (!props.taskId || !readyStep.value || saving.value) return
	try {
		await mutateAsync({
			task: props.taskId,
			steps: steps.value.map(step => ({title: step.title.trim(), effort: effortFor(step.effort)!})),
		})
	} catch {
		return // The task mutation surfaces the error and preserves the draft.
	}
	await cancel()
}

async function cancel() {
	open.value = false
	scope.value = ''
	steps.value = []
	stepEffort.value = DEFAULT_STEP_EFFORT
	estimateVisible.value = false
	capacityReached.value = false
	await nextTick()
	openButton.value?.$el?.focus()
}
</script>
