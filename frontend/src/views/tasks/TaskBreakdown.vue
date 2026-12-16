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
			<p v-if="steps.length">
				{{ t('task.plan.effortScale') }} {{ t('task.breakdown.scale') }}
			</p>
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
						v-model="step.conditions"
						class="input"
						:aria-label="t('task.breakdown.conditionsForStep', {number: index + 1})"
						:placeholder="t('task.breakdown.conditionsHint')"
					>
					<input
						:value="step.override ?? stepEstimates[index]?.effort ?? ''"
						class="input"
						type="number"
						:min="MIN_EFFORT"
						:max="MAX_EFFORT"
						step="1"
						:aria-label="t('task.breakdown.effortForStep', {number: index + 1})"
						@input="setStepEffort(step, $event)"
						@blur="restoreStepSuggestion(step)"
					>
					<p v-if="step.title.trim()">
						{{ stepEstimateNote(index) }}
					</p>
					<label v-if="people.length > 1">
						{{ t('task.breakdown.goesTo') }}
						<select
							v-model.number="step.assigneeId"
							class="input"
							:aria-label="t('task.breakdown.goesToForStep', {number: index + 1})"
						>
							<option :value="0">{{ t('task.breakdown.nobodyYet') }}</option>
							<option
								v-for="person in people"
								:key="person.id"
								:value="person.id"
							>
								{{ person.name || person.username }}
							</option>
						</select>
					</label>
					<details v-if="index > 0">
						<summary>
							{{ t('task.breakdown.waitsFor') }}
							<template v-if="dependencyIndexes(index).length">
								{{ t('task.breakdown.waitsForSummary', {steps: dependencyIndexes(index).map(i => i + 1).join(', ')}) }}
							</template>
						</summary>
						<p class="help">
							{{ t('task.breakdown.waitsForHint') }}
						</p>
						<label
							v-for="(earlier, earlierIndex) in steps.slice(0, index)"
							:key="earlier.id"
							class="checkbox is-block"
						>
							<input
								type="checkbox"
								:checked="step.dependsOn.includes(earlier.id)"
								@change="toggleDependency(step, earlier.id)"
							>
							{{ t('task.breakdown.step', {number: earlierIndex + 1}) }}: {{ earlier.title.trim() }}
						</label>
					</details>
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
				<XButton
					variant="secondary"
					@click="estimateVisible = true"
				>
					{{ t('task.breakdown.estimate') }}
				</XButton>
				<div v-if="estimateVisible">
					<p>
						<template v-if="estimate.effort === null">
							{{ t('task.breakdown.originalOverDay') }}
						</template>
						<template v-else>
							{{ t('task.breakdown.estimateResult', {effort: estimate.effort, confidence: t(`task.breakdown.${estimate.confidence}`)}) }}
							{{ t('task.breakdown.assumptions', {steps: estimate.stepCount, points: estimate.detailPoints}) }}
						</template>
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
						{{ t('task.breakdown.readyStep', {step: readyStep, effort: stepEfforts[0]}) }}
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
import {computed, nextTick, ref, watch} from 'vue'
import {useMutation, useQuery} from '@tanstack/vue-query'
import {saveTaskBreakdownOptions, taskBreakdownQuery} from '@/client/queries/taskBreakdown'
import {projectUserSearchQuery} from '@/client/queries/userSearch'
import {useI18n} from 'vue-i18n'

import XButton from '@/components/input/Button.vue'
import {
	estimateBreakdownEffort,
	estimateStepDifficulty,
	firstStepFromProse,
	MAX_BREAKDOWN_STEPS,
	MAX_EFFORT,
	MAX_STEP_TITLE,
	MIN_EFFORT,
	stepsFromDescription,
	stepsFromScope,
} from './taskBreakdown'

const props = withDefaults(defineProps<{title: string, description: string, taskId?: number, projectId?: number, canWrite?: boolean, startOpen?: boolean}>(), {
	projectId: undefined,
	canWrite: true,
	startOpen: false,
})
const open = ref(false)
const {data: summary} = useQuery(computed(() => taskBreakdownQuery(props.taskId ?? 0, !!props.taskId)))
const {mutateAsync, isPending: saving} = useMutation(saveTaskBreakdownOptions())
// People who can see the project; a step can go to one of them.
const {data: projectUsers} = useQuery(computed(() => ({
	...projectUserSearchQuery(props.projectId ?? 0, ''),
	enabled: open.value && !!props.projectId,
})))
const people = computed(() => projectUsers.value ?? [])
const {t} = useI18n()
const openButton = ref<InstanceType<typeof XButton> | null>(null)
const scopeInput = ref<HTMLTextAreaElement | null>(null)
const scope = ref('')
interface DraftStep {
	id: number
	title: string
	conditions: string
	override: number | '' | null
	// Ids of the steps this one waits for. Steps wait for nothing unless asked.
	dependsOn: number[]
	assigneeId: number
}

const steps = ref<DraftStep[]>([])
const estimateVisible = ref(false)
const capacityReached = ref(false)
let nextStepId = 0

const stepEstimates = computed(() => steps.value.map(step => estimateStepDifficulty(step.title, step.conditions)))
const stepEfforts = computed(() => stepEstimates.value.map((estimate, index) => steps.value[index]?.override ?? estimate.effort))
const hasInvalidEffort = computed(() => stepEfforts.value.some(effort =>
	typeof effort !== 'number' || !Number.isInteger(effort) || effort < MIN_EFFORT || effort > MAX_EFFORT,
))
const parentEffort = computed(() => stepEfforts.value.reduce<number>((total, effort) => total + (typeof effort === 'number' ? effort : 0), 0))
const estimate = computed(() => estimateBreakdownEffort(
	props.title,
	props.description,
	'',
	new Set(stepsFromDescription(props.description)).size,
))
const hasLongStep = computed(() => steps.value.some(step => [...step.title.trim()].length > MAX_STEP_TITLE))
const readyStep = computed(() => {
	if (hasInvalidEffort.value || hasLongStep.value || steps.value.some(step => !step.title.trim())) {
		return ''
	}
	return steps.value[0]?.title.trim()
})

function addStep(title: string) {
	steps.value.push({id: nextStepId++, title, conditions: '', override: null, dependsOn: [], assigneeId: 0})
}

function setStepEffort(step: DraftStep, event: Event) {
	const input = event.target as HTMLInputElement
	step.override = input.value === '' ? '' : input.valueAsNumber
}

function restoreStepSuggestion(step: DraftStep) {
	if (step.override === '') {
		step.override = null
	}
}

function stepEstimateNote(index: number) {
	const estimate = stepEstimates.value[index]
	if (estimate?.effort === null) {
		return t('task.breakdown.stepOverDay')
	}
	if (estimate?.effort === MAX_EFFORT) {
		return t('task.breakdown.stepFullDay')
	}
	if (!estimate?.signals.length) {
		return t('task.breakdown.stepUnclear')
	}
	return t('task.breakdown.stepAssumptions', {
		signals: estimate.signals.map(signal => t(`task.breakdown.stepSignals.${signal}`)).join(', '),
	})
}

// Only earlier steps count, so moving a step above one it waited for drops that wait.
function dependencyIndexes(index: number) {
	const step = steps.value[index]
	if (!step) return []
	return steps.value.slice(0, index).flatMap((earlier, earlierIndex) => step.dependsOn.includes(earlier.id) ? [earlierIndex] : [])
}

function toggleDependency(step: DraftStep, earlierId: number) {
	step.dependsOn = step.dependsOn.includes(earlierId)
		? step.dependsOn.filter(id => id !== earlierId)
		: [...step.dependsOn, earlierId]
}

function moveUp(index: number) {
	const step = steps.value[index]
	if (step && index > 0) {
		steps.value.splice(index, 1)
		steps.value.splice(index - 1, 0, step)
	}
}

// Opened from the home page's Too big button: go straight to the breakdown once we know it has no steps yet.
const stopAutoOpen = watch(summary, value => {
	if (!props.startOpen || !props.canWrite || (props.taskId && value === undefined)) {
		return
	}
	stopAutoOpen()
	if (!open.value && !value?.has_steps) {
		void start()
	}
}, {immediate: true})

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
		const first = firstStepFromProse(props.title, scope.value)
		addStep(first ? t(`task.breakdown.firstStep.${first.kind}`, {subject: first.subject}) : t('task.breakdown.clarify'))
	}
}

async function save() {
	if (!props.taskId || !readyStep.value || saving.value) return
	try {
		await mutateAsync({
			task: props.taskId,
			steps: steps.value.map((step, index) => {
				const dependsOn = dependencyIndexes(index)
				return {
					title: step.title.trim(),
					effort: Number(stepEfforts.value[index]),
					...(dependsOn.length ? {depends_on: dependsOn} : {}),
					...(step.assigneeId ? {assignee_id: step.assigneeId} : {}),
				}
			}),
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
	estimateVisible.value = false
	capacityReached.value = false
	await nextTick()
	openButton.value?.$el?.focus()
}
</script>
