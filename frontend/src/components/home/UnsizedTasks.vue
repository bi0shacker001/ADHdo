<template>
	<section
		v-if="tasks.length"
		class="is-max-width-desktop has-text-start mbs-4"
	>
		<h2>{{ t('home.unsized.title') }}</h2>
		<p class="help">{{ t('home.unsized.hint') }}</p>
		<ul>
			<li
				v-for="task in tasks"
				:key="task.id"
				class="mbe-2"
			>
				<RouterLink :to="{name: 'task.detail', params: {id: task.id}}">
					{{ task.title }}
				</RouterLink>
				<div class="unsized-actions">
					<select
						class="select"
						:aria-label="t('home.unsized.setEffort', {title: task.title})"
						:disabled="update.isPending.value"
						@change="setEffort(task.id, $event)"
					>
						<option value="">{{ t('home.unsized.effortPlaceholder') }}</option>
						<option
							v-for="points in 20"
							:key="points"
							:value="points"
						>
							{{ points }}
						</option>
					</select>
					<label>
						<span>{{ t('home.unsized.pickDay') }}</span>
						<input
							class="input"
							type="date"
							:aria-label="t('home.unsized.pickDayFor', {title: task.title})"
							:disabled="update.isPending.value"
							@change="pickDay(task.id, $event)"
						>
					</label>
				</div>
			</li>
		</ul>
		<XButton
			v-if="!showAll && total > tasks.length"
			variant="tertiary"
			@click="showAll = true"
		>
			{{ t('home.unsized.showAll') }}
		</XButton>
	</section>
</template>

<script setup lang="ts">
import {computed, ref} from 'vue'
import {useQuery} from '@tanstack/vue-query'
import {useI18n} from 'vue-i18n'
import {tasksQuery, type TaskScope} from '@/client/queries/tasks'
import {useUpdateTaskMutation} from '@/client/queries/taskMutations'
import {endOfLocalDay} from './unsizedTasks'

const {t} = useI18n()
const showAll = ref(false)
const scope = computed<TaskScope>(() => ({
	params: {
		per_page: showAll.value ? 50 : 3,
		sort_by: ['created', 'id'],
		order_by: ['asc', 'asc'],
		// Only tasks nobody has sized. Self-care routines have their own page.
		filter: 'done = false && unsized = true && task_type != self_care',
	},
}))
const {data} = useQuery(() => tasksQuery(scope.value))
const tasks = computed(() => data.value?.items ?? [])
const total = computed(() => data.value?.total ?? 0)
const update = useUpdateTaskMutation()

function setEffort(id: number, event: Event) {
	const value = Number((event.target as HTMLSelectElement).value)
	if (Number.isInteger(value) && value >= 1 && value <= 20) {
		update.mutate({id, effort: value})
	}
}

function pickDay(id: number, event: Event) {
	const due = endOfLocalDay((event.target as HTMLInputElement).value)
	if (due) {
		update.mutate({id, due_date: due.toISOString()})
	}
}
</script>

<style lang="scss" scoped>
.unsized-actions {
	display: flex;
	flex-wrap: wrap;
	gap: .5rem;
	align-items: center;
}
</style>
