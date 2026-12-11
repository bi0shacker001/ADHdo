<template>
	<section v-if="completions.length">
		<h2 class="task-section-title">{{ t('task.history.title') }}</h2>
		<ul>
			<li
				v-for="completion in completions"
				:key="completion.id"
			>
				<time :datetime="completion.done_at">{{ formatDate(completion.done_at, 'lll') }}</time>
			</li>
		</ul>
	</section>
</template>

<script setup lang="ts">
import {computed} from 'vue'
import {useQuery} from '@tanstack/vue-query'
import {useI18n} from 'vue-i18n'
import {taskCompletionsQuery} from '@/client/queries/taskCompletions'
import {formatDate} from '@/helpers/time/formatDate'

const props = defineProps<{taskId: number}>()
const {t} = useI18n()
// Done dates only. Missed windows are not listed, so the history never reads as a record of failures.
const {data} = useQuery(() => taskCompletionsQuery(props.taskId, props.taskId > 0))
const completions = computed(() => data.value ?? [])
</script>
