<template>
	<section class="is-max-width-desktop has-text-start mbs-4">
		<h2 ref="planHeading" tabindex="-1">{{ $t('home.whatFitsNow') }}</h2>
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
				{{ plan.selected.length ? $t('task.plan.used', {used: plan.selected[0]?.effort ?? 0, budget}) : $t('task.plan.empty') }}
			</p>
			<template
				v-for="group in groups"
				:key="group.label"
			>
				<component
					:is="group.collapsed ? 'details' : 'div'"
					v-if="group.items.length"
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
							<span class="mie-2">
								· {{ $t('task.plan.points', item.effort) }}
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
		<form @submit.prevent="planToday">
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
			<XButton
				type="submit"
				:loading="pending"
				:disabled="pending"
			>
				{{ $t('task.plan.submit') }}
			</XButton>
		</form>
	</section>
</template>

<script setup lang="ts">
import {computed, ref} from 'vue'
import {useQuery} from '@tanstack/vue-query'

import {taskPlanQuery, type TaskPlanItem} from '@/client/queries/taskPlan'
import {useUpdateTaskMutation} from '@/client/queries/taskMutations'
import {useProjects} from '@/composables/useProjects'
import {PERMISSIONS} from '@/constants/permissions'
import {formatDate} from '@/helpers/time/formatDate'
import {deadlineText} from '@/helpers/time/deadlineText'
import {useGlobalNow} from '@/composables/useGlobalNow'

const {now} = useGlobalNow()
const planHeading = ref<HTMLHeadingElement | null>(null)
const startingBudget = 3
const draftBudget = ref<number | ''>(startingBudget)
const budget = ref(startingBudget)
const timezone = Intl.DateTimeFormat().resolvedOptions().timeZone
const {data: plan, error, isFetching, refetch} = useQuery(() => ({...taskPlanQuery(budget.value, timezone), refetchInterval: 60_000}))
const update = useUpdateTaskMutation()
const projectList = useProjects()
const pending = computed(() => isFetching.value || update.isPending.value)
const groups = computed(() => [
	{label: 'home.whatFitsNow', items: plan.value?.selected.slice(0, 1) ?? [], collapsed: false, actionable: true},
	// Tasks that did not fit are listed quietly, without counts or a reason that reads as a failure.
	{label: 'task.plan.notPlanned', items: [...(plan.value?.conflicts ?? []), ...(plan.value?.unfit ?? [])], collapsed: true, actionable: false},
])

function planToday() {
	if (draftBudget.value === '' || !Number.isSafeInteger(draftBudget.value) || draftBudget.value < 0) return
	if (budget.value === draftBudget.value) {
		void refetch()
	} else {
		budget.value = draftBudget.value
	}
}

function canWrite(item: TaskPlanItem) {
	return (projectList.projects[item.project_id]?.max_permission ?? 0) > PERMISSIONS.READ
}

function complete(item: TaskPlanItem) {
	update.mutate({id: item.id, done: true}, {
		onSuccess: () => {
			const remaining = Math.max(0, (budget.value ?? 0) - item.effort)
			budget.value = remaining
			draftBudget.value = remaining
			planHeading.value?.focus({preventScroll: true})
		},
	})
}

function skip(item: TaskPlanItem) {
	update.mutate({id: item.id, recommend_after: item.skip_until}, {
		onSuccess: () => planHeading.value?.focus({preventScroll: true}),
	})
}
</script>
