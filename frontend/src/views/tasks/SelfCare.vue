<template>
	<section class="content is-max-width-desktop">
		<h1>{{ t('selfCare.title') }}</h1>
		<p>{{ t('selfCare.description') }}</p>
		<p v-if="isPending" role="status">
			{{ t('misc.loading') }}
		</p>
		<p v-else-if="isError" role="alert">
			{{ t('selfCare.loadError') }}
		</p>
		<p v-else-if="!total">
			{{ t('selfCare.empty') }}
		</p>
		<template v-else>
			<ul>
				<li v-for="task in tasks" :key="task.id">
					<RouterLink :to="{name: 'task.detail', params: {id: task.id}}">
						{{ task.title }}
					</RouterLink>
				</li>
			</ul>
			<Pagination :total-pages="totalPages" :current-page="page" />
		</template>
	</section>
</template>

<script setup lang="ts">
import {computed} from 'vue'
import {useI18n} from 'vue-i18n'
import {useRoute} from 'vue-router'
import {getDefaultTaskFilterParams, type TaskScope} from '@/client/queries/tasks'
import Pagination from '@/components/misc/Pagination.vue'
import {useTasks} from '@/composables/useTasks'
import {useTitle} from '@/composables/useTitle'

const {t} = useI18n()
useTitle(() => t('selfCare.title'))

const route = useRoute()
const page = computed(() => {
	const value = Number(route.query.page)
	return Number.isSafeInteger(value) && value > 0 ? value : 1
})
const scope: TaskScope = {
	params: {
		...getDefaultTaskFilterParams(),
		sort_by: ['id'],
		order_by: ['desc'],
		filter: 'task_type = self_care && done = false',
		expand: [],
	},
}
const {tasks, total, totalPages, isPending, isError} = useTasks(scope, {page})
</script>
