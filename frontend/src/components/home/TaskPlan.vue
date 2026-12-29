<template>
	<section class="is-max-width-desktop has-text-start mbs-4">
		<h2
			ref="planHeading"
			tabindex="-1"
		>
			{{ $t('home.whatFitsNow') }}
		</h2>
		<p
			v-if="error"
			role="alert"
			class="mbs-2"
		>
			{{ $t('task.plan.loadError') }}
		</p>
		<div
			v-if="plan"
			class="mbs-2"
			:aria-busy="pending"
		>
			<p aria-live="polite">
				<template v-if="dayComplete">
					{{ $t('task.plan.dayComplete') }}
				</template>
				<template v-else-if="plan.done_today">
					{{ $t('task.plan.doneToday', {done: plan.done_today, budget}) }}
				</template>
				<template v-else-if="!plan.selected.length">
					{{ $t('task.plan.empty') }}
				</template>
			</p>
			<template
				v-for="group in groups"
				:key="group.label"
			>
				<component
					:is="group.collapsed ? 'details' : 'div'"
					v-if="group.items.length && !(dayComplete && group.actionable)"
					class="mbe-2"
				>
					<summary v-if="group.collapsed">
						{{ $t(group.label) }}
					</summary>
					<ul>
						<li
							v-for="item in group.items"
							:key="item.id"
						>
							<RouterLink :to="{name: 'task.detail', params: {id: item.id}}">
								{{ item.title }}
							</RouterLink>
							<span
								v-if="taskSupport.show_effort"
								class="mie-2"
							>
								· {{ $t('task.plan.points', item.effort) }}
							</span>
							<span
								v-if="item.shared_today"
								class="mie-2"
							>
								· {{ $t('task.plan.yourShare') }}
							</span>
							<span
								v-if="item.deadline"
								class="mie-2"
							>
								{{ deadlineText($t, item.deadline, now) }}
							</span>
							<span
								v-if="item.deadline && Date.parse(item.recommended_at) > Date.parse(item.deadline)"
								class="mie-2"
							>
								{{ $t('task.plan.availableFrom', {date: formatDate(item.recommended_at, 'lll')}) }}
							</span>
							<template v-if="group.actionable && canWrite(item)">
								<XButton
									variant="tertiary"
									:disabled="pending"
									@click="complete(item)"
								>
									{{ $t('task.plan.complete') }}
								</XButton>
								<XButton
									variant="tertiary"
									:disabled="pending"
									@click="skip(item)"
								>
									{{ $t('task.plan.skip') }}
								</XButton>
								<XButton
									v-if="item.claimable && authStore.authUser && authStore.info"
									variant="tertiary"
									:disabled="pending"
									:aria-label="$t('task.plan.claimTask', {task: item.title})"
									@click="claim(item)"
								>
									{{ $t('task.plan.claim') }}
								</XButton>
								<XButton
									variant="tertiary"
									:to="{name: 'task.detail', params: {id: item.id}, query: {breakdown: '1'}}"
								>
									{{ $t('task.breakdown.open') }}
								</XButton>
							</template>
						</li>
					</ul>
				</component>
			</template>
		</div>
		<form @submit.prevent="setBudget">
			<label for="task-plan-budget">{{ $t('task.plan.budget') }}</label>
			<input
				id="task-plan-budget"
				v-model="draftBudget"
				class="input mbe-2"
				type="number"
				min="0"
				:max="Number.MAX_SAFE_INTEGER"
				step="1"
				required
			>
			<label
				v-if="canSaveSettings"
				class="checkbox mbe-2"
			>
				<input
					v-model="everyWeekday"
					type="checkbox"
				>
				{{ $t('task.plan.everyWeekday', {day: weekdayName}) }}
			</label>
			<XButton
				type="submit"
				:loading="pending"
				:disabled="pending"
			>
				{{ $t('task.plan.submit') }}
			</XButton>
		</form>
		<p
			v-if="dayBudget.low"
			class="mbs-2"
		>
			{{ $t('task.plan.lowDayOn') }}
			<XButton
				variant="tertiary"
				:disabled="pending"
				@click="backToUsual"
			>
				{{ $t('task.plan.backToUsual') }}
			</XButton>
		</p>
		<XButton
			v-else
			variant="secondary"
			class="mbs-2"
			:disabled="pending"
			@click="lowDay"
		>
			{{ $t('task.plan.lowDay') }}
		</XButton>
	</section>
</template>

<script setup lang="ts">
import {computed, ref, watch} from 'vue'
import {useQuery} from '@tanstack/vue-query'

import {taskPlanQuery, type TaskPlanItem} from '@/client/queries/taskPlan'
import {useAddTaskAssigneeMutation, useUpdateTaskMutation} from '@/client/queries/taskMutations'
import {useProjects} from '@/composables/useProjects'
import {PERMISSIONS} from '@/constants/permissions'
import {formatDate} from '@/helpers/time/formatDate'
import {deadlineText} from '@/helpers/time/deadlineText'
import {useGlobalNow} from '@/composables/useGlobalNow'
import {useAuthStore} from '@/stores/auth'
import {useUpdateFrontendSettingsMutation} from '@/client/queries/account'
import type {FrontendSettings} from '@/helpers/userSettings'
import {normalizeTaskSupport, presentedTasks} from '@/helpers/taskSupport'
import {budgetForDay, localDateKey, lowDayBudget, weekdayBudget} from './dayBudget'

const {now} = useGlobalNow()
const planHeading = ref<HTMLHeadingElement | null>(null)
const authStore = useAuthStore()
const updateFrontendSettings = useUpdateFrontendSettingsMutation()
const canSaveSettings = computed(() => Boolean(authStore.session) && !authStore.isLinkShareAuth)

// A link share has no settings to save into, so its budget lives only on this page.
const localBudget = ref<{date: string, budget: number, low?: boolean} | null>(null)
const budgetSettings = computed(() => ({
	effort_budgets: authStore.settings.frontend_settings.effort_budgets,
	effort_budget_today: localBudget.value ?? authStore.settings.frontend_settings.effort_budget_today,
}))
const dayBudget = computed(() => budgetForDay(budgetSettings.value, now.value))
const budget = computed(() => dayBudget.value.budget)
const draftBudget = ref<number | ''>('')
watch(budget, value => {
	draftBudget.value = value
}, {immediate: true})
const everyWeekday = ref(false)
// The local link-share budget and unsaved controls belong to the session
// that created them, even when Home remains mounted through an account switch.
watch([() => authStore.session?.id, () => authStore.session?.type], () => {
	localBudget.value = null
	draftBudget.value = budget.value
	everyWeekday.value = false
}, {flush: 'sync'})
const weekdayName = computed(() => formatDate(now.value, 'dddd'))

const timezone = Intl.DateTimeFormat().resolvedOptions().timeZone
const {data: plan, error, isFetching} = useQuery(() => ({...taskPlanQuery(budget.value, timezone, authStore.session), refetchInterval: 60_000}))
const update = useUpdateTaskMutation()
const addAssignee = useAddTaskAssigneeMutation()
const projectList = useProjects()
const pending = computed(() => isFetching.value || update.isPending.value || addAssignee.isPending.value || updateFrontendSettings.isPending.value)
// Points already done still count after the budget is lowered, so the day can be complete.
const dayComplete = computed(() => plan.value !== undefined && plan.value.done_today > 0 && budget.value <= plan.value.done_today)
const taskSupport = computed(() => normalizeTaskSupport(canSaveSettings.value ? authStore.settings.frontend_settings.task_support : null))
const groups = computed(() => [
	{label: 'home.whatFitsNow', items: presentedTasks(plan.value?.selected ?? [], taskSupport.value), collapsed: false, actionable: true},
	// Tasks that did not fit are listed quietly, without counts or a reason that reads as a failure.
	{label: 'task.plan.notPlanned', items: [...(plan.value?.conflicts ?? []), ...(plan.value?.unfit ?? [])], collapsed: true, actionable: false},
])

function saveBudgetSettings(frontendSettings: Partial<FrontendSettings>) {
	const session = authStore.session
	if (!session || authStore.isLinkShareAuth) {
		localBudget.value = frontendSettings.effort_budget_today ?? null
		return
	}
	localBudget.value = null
	updateFrontendSettings.mutate({id: session.id, type: session.type, frontendSettings})
}

function setBudget() {
	if (draftBudget.value === '' || !Number.isSafeInteger(draftBudget.value) || draftBudget.value < 0) return
	if (everyWeekday.value && canSaveSettings.value) {
		saveBudgetSettings({
			effort_budgets: {...(authStore.settings.frontend_settings.effort_budgets ?? {}), [String(now.value.getDay())]: draftBudget.value},
			effort_budget_today: null,
		})
		everyWeekday.value = false
		return
	}
	saveBudgetSettings({effort_budget_today: {date: localDateKey(now.value), budget: draftBudget.value}})
}

function lowDay() {
	const usual = weekdayBudget(budgetSettings.value, now.value)
	saveBudgetSettings({effort_budget_today: {date: localDateKey(now.value), budget: lowDayBudget(usual), low: true}})
}

function backToUsual() {
	saveBudgetSettings({effort_budget_today: null})
}

function canWrite(item: TaskPlanItem) {
	return (projectList.projects[item.project_id]?.max_permission ?? 0) > PERMISSIONS.READ
}

function complete(item: TaskPlanItem) {
	// The server counts completed points against today's budget, so the plan refreshes by itself.
	update.mutate({id: item.id, done: true}, {
		onSuccess: () => planHeading.value?.focus({preventScroll: true}),
	})
}

// Claiming makes the task yours: it stays in your plan and you get its reminders.
function claim(item: TaskPlanItem) {
	const me = authStore.info
	if (!me?.id) return
	addAssignee.mutate({taskId: item.id, user: {...me, id: me.id}}, {
		onSuccess: () => planHeading.value?.focus({preventScroll: true}),
	})
}

function skip(item: TaskPlanItem) {
	update.mutate({id: item.id, recommend_after: item.skip_until}, {
		onSuccess: () => planHeading.value?.focus({preventScroll: true}),
	})
}
</script>
