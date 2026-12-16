<template>
	<div class="content">
		<h1>{{ t('migrate.marvin.title') }}</h1>
		<p>{{ t('migrate.marvin.description') }}</p>
		<p>{{ t('migrate.marvin.limits') }}</p>
		<ul>
			<li>{{ t('migrate.marvin.supportedFields') }}</li>
			<li>{{ t('migrate.marvin.unsupportedFields') }}</li>
		</ul>
		<label class="label" for="marvin-record-file">{{ t('migrate.marvin.file') }}</label>
		<input
			id="marvin-record-file"
			type="file"
			accept=".json,.lzma"
			@change="inspect"
		>

		<p v-if="error" role="alert" class="help is-danger">
			{{ t(`migrate.marvin.errors.${error}`) }}
		</p>
		<div v-if="result" aria-live="polite">
			<p>{{ t('migrate.marvin.summary', {
				tasks: result.taskCount,
				skipped: result.skippedTasks,
				other: result.otherRecords,
				fields: result.unmappedTaskFields,
			}) }}</p>
			<div v-if="result.rows.length" class="table-container">
				<table class="table">
					<caption>{{ t('migrate.marvin.sample', {count: result.rows.length}) }}</caption>
					<thead>
						<tr>
							<th scope="col">{{ t('migrate.marvin.taskTitle') }}</th>
							<th scope="col">{{ t('migrate.marvin.completed') }}</th>
							<th scope="col">{{ t('task.detail.properties.dueDate') }}</th>
							<th scope="col">{{ t('migrate.marvin.scheduledDate') }}</th>
							<th scope="col">{{ t('migrate.marvin.notePresent') }}</th>
						</tr>
					</thead>
					<tbody>
						<tr v-for="(row, index) in result.rows" :key="index">
							<td>{{ row.title }}</td>
							<td>{{ flag(row.done) }}</td>
							<td>{{ row.dueDate ?? t('misc.notSet') }}</td>
							<td>{{ row.scheduledDate ?? t('misc.notSet') }}</td>
							<td>{{ flag(row.hasNote) }}</td>
						</tr>
					</tbody>
				</table>
			</div>
		</div>

		<RouterLink :to="{name: 'migrate.csv'}">{{ t('migrate.marvin.useCsv') }}</RouterLink>
	</div>
</template>

<script setup lang="ts">
import {ref} from 'vue'
import {useI18n} from 'vue-i18n'
import {useTitle} from '@/composables/useTitle'
import {MARVIN_PREVIEW_MAX_BYTES, previewMarvinRecords, type MarvinPreview} from './marvinPreview'

const {t} = useI18n()
useTitle(() => t('migrate.marvin.title'))

const error = ref('')
const result = ref<MarvinPreview | null>(null)
let revision = 0

function flag(value: boolean | null) {
	return t(value === null ? 'misc.notSet' : value ? 'migrate.marvin.yes' : 'migrate.marvin.no')
}

async function inspect(event: Event) {
	const file = (event.target as HTMLInputElement).files?.[0]
	const current = ++revision
	error.value = ''
	result.value = null
	if (!file) return
	if (file.name.toLowerCase().endsWith('.lzma')) {
		error.value = 'compressed'
		return
	}
	if (file.size > MARVIN_PREVIEW_MAX_BYTES) {
		error.value = 'tooLarge'
		return
	}
	try {
		const parsed = previewMarvinRecords(await file.text())
		if (current !== revision) return
		if ('error' in parsed) {
			error.value = parsed.error
		} else {
			result.value = parsed.preview
		}
	} catch {
		if (current === revision) error.value = 'readFailed'
	}
}
</script>
