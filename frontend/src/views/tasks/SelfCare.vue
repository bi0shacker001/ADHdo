<template>
	<section class="content is-max-width-desktop">
		<h1>{{ t('selfCare.title') }}</h1>
		<p>{{ t('selfCare.description') }}</p>
		<form class="mbe-4" @submit.prevent="save">
			<fieldset :disabled="saving">
				<div class="field">
					<label for="self-care-title" class="label">{{ t('selfCare.routineTitle') }}</label>
					<input id="self-care-title" ref="titleInput" v-model="title" class="input" required>
				</div>
				<div class="field">
					<label for="self-care-start" class="label">{{ t('selfCare.startWindow') }}</label>
					<input id="self-care-start" v-model="start" class="input" type="datetime-local" required>
				</div>
				<div class="field">
					<label for="self-care-end" class="label">{{ t('selfCare.endWindow') }}</label>
					<input id="self-care-end" v-model="end" class="input" type="datetime-local" required>
				</div>
				<div class="field">
					<label for="self-care-repeat" class="label">{{ t('selfCare.repeat') }}</label>
					<select id="self-care-repeat" v-model.number="repeatAfter" class="input">
						<option :value="0">{{ t('selfCare.once') }}</option>
						<option :value="86400">{{ t('selfCare.every24Hours') }}</option>
						<option :value="604800">{{ t('selfCare.every7Days') }}</option>
					</select>
				</div>
				<div class="field">
					<span class="label">{{ t('task.plan.effort') }}</span>
					<TaskEffortInput v-model="effort" :disabled="saving" />
				</div>
				<XButton type="submit" :loading="saving" :disabled="unconfirmed">
					{{ t('selfCare.save') }}
				</XButton>
			</fieldset>
			<p v-if="saveError" role="alert" class="help is-danger">{{ saveError }}</p>
			<p v-if="savedTitle" role="status">{{ t('selfCare.saved', {title: savedTitle}) }}</p>
		</form>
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
					<p v-if="!hasWindow(task)" class="help">{{ t('selfCare.windowNeeded') }}</p>
					<XButton
						variant="tertiary"
						type="button"
						:disabled="updatingWindow"
						:aria-label="t('selfCare.editNamedWindow', {title: task.title})"
						:aria-expanded="editingId === task.id"
						:aria-controls="editingId === task.id ? `self-care-window-${task.id}` : undefined"
						@click="editWindow(task, $event)"
					>
						{{ t('selfCare.editWindow') }}
					</XButton>
					<form v-if="editingId === task.id" :id="`self-care-window-${task.id}`" @submit.prevent="saveWindow(task.id)">
						<fieldset :disabled="updatingWindow">
							<div class="field">
								<span id="self-care-edit-start" class="label">{{ t('selfCare.startWindow') }}</span>
								<Datepicker
									v-model="editedStart"
									aria-labelledby="self-care-edit-start"
									:title="t('selfCare.startWindow')"
								/>
							</div>
							<div class="field">
								<span id="self-care-edit-end" class="label">{{ t('selfCare.endWindow') }}</span>
								<Datepicker
									v-model="editedEnd"
									aria-labelledby="self-care-edit-end"
									:title="t('selfCare.endWindow')"
								/>
							</div>
							<XButton type="submit" :loading="updatingWindow">{{ t('selfCare.saveWindow') }}</XButton>
							<XButton type="button" variant="secondary" @click="closeWindowEditor">{{ t('misc.cancel') }}</XButton>
						</fieldset>
						<p v-if="windowError" class="help is-danger" role="alert">{{ windowError }}</p>
					</form>
				</li>
			</ul>
			<Pagination :total-pages="totalPages" :current-page="page" />
		</template>
		<p v-if="windowSaved" role="status">{{ t('selfCare.windowSaved') }}</p>
	</section>
</template>

<script setup lang="ts">
import {computed, nextTick, ref} from 'vue'
import {useMutation} from '@tanstack/vue-query'
import type {Task} from '@/client/generated'
import {ApiError} from '@/client/problem'
import {createSelfCareTaskOptions} from '@/client/queries/selfCare'
import {useUpdateTaskMutation} from '@/client/queries/taskMutations'
import Datepicker from '@/components/input/Datepicker.vue'
import XButton from '@/components/input/Button.vue'
import TaskEffortInput from '@/components/tasks/partials/TaskEffortInput.vue'
import {useI18n} from 'vue-i18n'
import {useRoute, useRouter} from 'vue-router'
import {getDefaultTaskFilterParams, type TaskScope} from '@/client/queries/tasks'
import Pagination from '@/components/misc/Pagination.vue'
import {useTasks} from '@/composables/useTasks'
import {useTitle} from '@/composables/useTitle'
import {parseDateOrNull} from '@/helpers/parseDateOrNull'

const {t} = useI18n()
useTitle(() => t('selfCare.title'))

const route = useRoute()
const router = useRouter()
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

function hasWindow(task: Task) {
	const startDate = parseDateOrNull(task.start_date)
	const endDate = parseDateOrNull(task.end_date)
	return startDate !== null && endDate !== null && endDate > startDate
}

const update = useUpdateTaskMutation()
const editingId = ref<number | null>(null)
const editedStart = ref<Date | null>(null)
const editedEnd = ref<Date | null>(null)
const windowError = ref('')
const windowSaved = ref(false)
const updatingWindow = update.isPending
let editTrigger: HTMLElement | null = null

async function editWindow(task: Task, event: MouseEvent) {
	if (updatingWindow.value) return
	if (editingId.value === task.id) {
		closeWindowEditor()
		return
	}
	editTrigger = event.currentTarget instanceof HTMLElement ? event.currentTarget : null
	editingId.value = task.id
	editedStart.value = parseDateOrNull(task.start_date)
	editedEnd.value = parseDateOrNull(task.end_date)
	windowError.value = ''
	windowSaved.value = false
	await nextTick()
	document.querySelector<HTMLElement>(`#self-care-window-${task.id} button`)?.focus()
}

async function closeWindowEditor() {
	if (updatingWindow.value) return
	const button = editTrigger
	editTrigger = null
	editingId.value = null
	windowError.value = ''
	await nextTick()
	button?.focus()
}

async function saveWindow(id: number) {
	if (updatingWindow.value) return
	const startsAt = parseDateOrNull(editedStart.value)
	const endsAt = parseDateOrNull(editedEnd.value)
	if (!startsAt || !endsAt || startsAt >= endsAt) {
		windowError.value = t('selfCare.invalidWindow')
		return
	}
	windowError.value = ''
	try {
		await update.mutateAsync({id, start_date: startsAt.toISOString(), end_date: endsAt.toISOString()})
		await closeWindowEditor()
		windowSaved.value = true
	} catch {
		windowError.value = t('selfCare.windowSaveFailed')
	}
}

const create = useMutation(createSelfCareTaskOptions())
const title = ref('')
const titleInput = ref<HTMLInputElement | null>(null)
const start = ref('')
const end = ref('')
const effort = ref<number | null>(null)
const repeatAfter = ref(0)
const saving = ref(false)
const unconfirmed = ref(false)
const saveError = ref('')
const savedTitle = ref('')

async function save() {
	if (saving.value || unconfirmed.value) return
	const trimmedTitle = title.value.trim()
	const startsAt = new Date(start.value)
	const endsAt = new Date(end.value)
	savedTitle.value = ''
	saveError.value = ''
	if (!trimmedTitle) {
		saveError.value = t('project.create.addTitleRequired')
		titleInput.value?.focus()
		return
	}
	if (!(endsAt.getTime() > startsAt.getTime())) {
		saveError.value = t('selfCare.invalidWindow')
		return
	}
	saving.value = true
	try {
		await create.mutateAsync({
			title: trimmedTitle,
			start_date: startsAt.toISOString(),
			end_date: endsAt.toISOString(),
			effort: effort.value ?? undefined,
			repeat_after: repeatAfter.value,
		})
	} catch (cause) {
		unconfirmed.value = !(cause instanceof ApiError && cause.status >= 400 && cause.status < 500 && cause.status !== 408)
		saveError.value = t(unconfirmed.value ? 'selfCare.unconfirmed' : 'selfCare.saveFailed')
		return
	} finally {
		saving.value = false
	}
	savedTitle.value = trimmedTitle
	title.value = ''
	start.value = ''
	end.value = ''
	effort.value = null
	repeatAfter.value = 0
	if (page.value > 1) await router.replace({name: 'tasks.self-care'})
	await nextTick()
	titleInput.value?.focus()
}
</script>
