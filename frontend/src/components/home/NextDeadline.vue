<template>
	<section class="is-max-width-desktop has-text-start mbs-4">
		<h2>{{ t('home.deadlines') }}</h2>
		<p v-if="isError" role="alert">{{ t('home.deadlinesLoadError') }}</p>
		<p v-else-if="isPending" role="status">{{ t('misc.loading') }}</p>
		<p v-else-if="deadline?.due_date">
			<RouterLink :to="{name: 'task.detail', params: {id: deadline.id}}">
				{{ deadline.title }}
			</RouterLink>
			· <span v-if="overdue">{{ t('task.detail.overdue') }} · </span>
			<time :datetime="deadline.due_date">
				{{ t('task.plan.deadline', {date: formatDate(deadline.due_date, 'lll')}) }}
			</time>
		</p>
		<p v-else>{{ t('home.noDeadlines') }}</p>
		<RouterLink :to="{name: 'tasks.range', query: {showOverdue: 'true'}}">
			{{ t('navigation.upcoming') }}
		</RouterLink>
	</section>
</template>

<script setup lang="ts">
import {computed} from 'vue'
import {useQuery} from '@tanstack/vue-query'
import {useI18n} from 'vue-i18n'
import {tasksQuery, type TaskScope} from '@/client/queries/tasks'
import {useGlobalNow} from '@/composables/useGlobalNow'
import {formatDate} from '@/helpers/time/formatDate'

const {t} = useI18n()
const timezone = Intl.DateTimeFormat().resolvedOptions().timeZone
const scope: TaskScope = {
	params: {
		per_page: 1,
		sort_by: ['due_date', 'id'],
		order_by: ['asc', 'asc'],
		filter: 'done = false && task_type != self_care && recurring = false && due_date > 0001-01-01T00:00:00Z && due_date < now/d+1d',
		filter_timezone: timezone,
	},
}
const {data, isError, isPending} = useQuery({...tasksQuery(scope), refetchInterval: 60_000})
const deadline = computed(() => data.value?.items[0])
const {now} = useGlobalNow()
const overdue = computed(() => {
	const due = deadline.value?.due_date
	return Boolean(due && Date.parse(due) <= now.value.getTime())
})
</script>
