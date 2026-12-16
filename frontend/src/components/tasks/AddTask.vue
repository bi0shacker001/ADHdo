<template>
	<div
		ref="taskAdd"
		class="task-add"
		@keydown.esc="handleEscape"
	>
		<div class="add-task__field field">
			<p class="control task-input-wrapper">
				<label
					class="is-sr-only"
					:for="textareaId"
				>
					{{ $t('project.list.addPlaceholder') }}
				</label>
				<span class="icon is-small task-icon">
					<Icon icon="tasks" />
				</span>
				<textarea
					:id="textareaId"
					ref="newTaskInput"
					v-model="newTaskTitle"
					v-focus="autofocus"
					class="add-task-textarea input"
					:class="{'textarea-empty': newTaskTitle === ''}"
					:placeholder="$t('project.list.addPlaceholder')"
					rows="1"
					:readonly="submitting || undefined"
					@keydown="resetEmptyTitleError"
					@keydown.enter="handleEnter"
				/>
				<QuickAddMagic
					v-if="!expanded"
					:highlight-hint-icon="taskAddHovered"
				/>
			</p>
			<p v-if="!hasDraft" class="control">
				<XButton
					class="add-task-button"
					:disabled="newTaskTitle === '' || submitting || showLoading || undefined"
					icon="plus"
					:loading="loading"
					:aria-label="$t('project.list.add')"
					@click="submit()"
				>
					<span class="button-text">
						{{ $t('project.list.add') }}
					</span>
				</XButton>
			</p>
			<p v-if="expandable" class="control">
				<XButton
					variant="secondary"
					:aria-controls="detailsId"
					:aria-expanded="expanded"
					:disabled="submitting"
					@click="toggleDetails"
				>
					{{ $t(detailsButtonLabel) }}
				</XButton>
			</p>
		</div>
		<div v-if="expandable" v-show="expanded" :id="detailsId" class="pbs-3 has-text-start">
			<fieldset :disabled="submitting">
				<div v-if="dateIntent" class="field">
					<label>
						<input v-model="draft.useDateFromTitle" type="checkbox">
						{{ $t('task.quickAdd.useDateFromTitle') }}
					</label>
					<p v-if="draft.useDateFromTitle" class="help">
						{{ $t('task.quickAdd.parsedTitle', {title: dateIntent.title}) }}
					</p>
				</div>
				<p v-else-if="hasOtherQuickAddSyntax" class="help">
					{{ $t('task.quickAdd.literalTitle') }}
				</p>
				<div class="field">
					<label class="label" :for="`${detailsId}-project`">{{ $t('task.quickAdd.project') }}</label>
					<select :id="`${detailsId}-project`" ref="projectInput" v-model.number="draft.projectId" class="input">
						<option :value="0">{{ $t('task.quickAdd.chooseProject') }}</option>
						<option v-for="project in writableProjects" :key="project.id" :value="project.id">{{ project.title }}</option>
					</select>
				</div>
				<div class="field">
					<label class="label" :for="`${detailsId}-description`">{{ $t('task.quickAdd.description') }}</label>
					<textarea :id="`${detailsId}-description`" v-model="draft.description" class="textarea" rows="3" />
				</div>
				<div class="field">
					<label class="label" :for="`${detailsId}-type`">{{ $t('functionalArea.taskType') }}</label>
					<select :id="`${detailsId}-type`" v-model="draft.taskType" class="input">
						<option value="ordinary">{{ $t('functionalArea.ordinary') }}</option>
						<option value="household_chore">{{ $t('functionalArea.household_chore') }}</option>
						<option v-if="isPrivateDraftProject || draft.taskType === 'self_care'" value="self_care" :disabled="!isPrivateDraftProject">
							{{ $t('functionalArea.self_care') }}
						</option>
					</select>
					<p v-if="draft.taskType === 'self_care' && !isPrivateDraftProject" class="help is-danger">
						{{ $t('task.quickAdd.privateAreaRequired') }}
					</p>
				</div>
				<div v-if="draft.taskType === 'household_chore'" class="field">
					<label class="label" :for="`${detailsId}-room`">{{ $t('household.room') }}</label>
					<input
						:id="`${detailsId}-room`"
						v-model="draft.room"
						class="input"
						type="text"
						maxlength="64"
						:placeholder="$t('household.roomPlaceholder')"
					>
				</div>
				<div class="field">
					<span class="label">{{ $t('task.plan.effort') }}</span>
					<TaskEffortInput v-model="draft.effort" :disabled="submitting" />
				</div>
				<div class="field">
					<span :id="`${detailsId}-due`" class="label">{{ $t('task.detail.properties.dueDate') }}</span>
					<Datepicker
						v-model="expandedDueDate"
						:aria-labelledby="`${detailsId}-due`"
						:title="$t('task.detail.properties.dueDate')"
						:disabled="submitting"
					/>
				</div>
				<div class="field">
					<span :id="`${detailsId}-recommend`" class="label">{{ $t('task.plan.recommendAfter') }}</span>
					<Datepicker
						v-model="draft.recommendAfter"
						:aria-labelledby="`${detailsId}-recommend`"
						:title="$t('task.plan.recommendAfter')"
						:disabled="submitting"
					/>
				</div>
				<div class="buttons">
					<XButton :disabled="saveUnconfirmed" :loading="submitting" @click="submit()">
						{{ $t('misc.save') }}
					</XButton>
					<XButton variant="secondary" @click="cancelDetails">
						{{ $t('misc.cancel') }}
					</XButton>
				</div>
			</fieldset>
		</div>
		<FormSelect
			v-if="currentArea && !hasDraft"
			v-model="selectedTaskType"
			:aria-label="$t('functionalArea.taskType')"
			:disabled="loading"
		>
			<option value="ordinary">{{ $t('functionalArea.ordinary') }}</option>
			<option value="household_chore">{{ $t('functionalArea.household_chore') }}</option>
			<option v-if="currentArea.area_visibility === 'private'" value="self_care">
				{{ $t('functionalArea.self_care') }}
			</option>
		</FormSelect>
		<Expandable :open="errorMessage !== ''">
			<p
				v-if="errorMessage !== ''"
				class="pbs-3 mbs-0 help is-danger"
				role="alert"
			>
				{{ errorMessage }}
			</p>
		</Expandable>
	</div>
</template>

<script setup lang="ts">
import {assertClientRequestContext, captureClientRequestContext} from '@/client/requestContext'
import {useCreateTaskMutation, useCreateTaskRelationMutation, type TaskType} from '@/client/queries/taskMutations'
import {computed, nextTick, reactive, ref, useId, watch} from 'vue'
import {useI18n} from 'vue-i18n'
import {useElementHover} from '@vueuse/core'
import {useRouter} from 'vue-router'

import {RELATION_KIND} from '@/types/IRelationKind'
import type {Task as ITask} from '@/client/generated'

import {ApiError} from '@/client/problem'
import {buildDefaultRemindersForQuickAdd} from '@/helpers/task'
import {taskRemindersFromSettings} from '@/helpers/userSettings'
import {PERMISSIONS} from '@/constants/permissions'
import Datepicker from '@/components/input/Datepicker.vue'
import TaskEffortInput from '@/components/tasks/partials/TaskEffortInput.vue'
import Expandable from '@/components/base/Expandable.vue'
import FormSelect from '@/components/input/FormSelect.vue'
import {useProjects} from '@/composables/useProjects'
import QuickAddMagic from '@/components/tasks/partials/QuickAddMagic.vue'
import {parseSubtasksViaIndention, type TaskWithParent} from '@/helpers/parseSubtasksViaIndention'
import {getLabelsFromPrefix, parseTaskText} from '@/modules/quickAddMagic'
import {runWrites} from '@/helpers/runWrites'
import {error} from '@/message'

import {useAuthStore} from '@/stores/auth'
import {useConfigStore} from '@/stores/config'
import {reportSkippedLabels, useQuickAddTask} from '@/composables/useQuickAddTask'

import {useAutoHeightTextarea} from '@/composables/useAutoHeightTextarea'
import {useDelayedLoading} from '@/composables/useDelayedLoading'

const {autofocus = true, expandable = false} = defineProps<{
	autofocus?: boolean,
	expandable?: boolean,
}>()

const emit = defineEmits<{
	tasksAdded: [tasks: ITask[]],
}>()

const textareaId = useId()
const detailsId = useId()

const newTaskTitle = ref('')
const {textarea: newTaskInput} = useAutoHeightTextarea(newTaskTitle)

const {t} = useI18n({useScope: 'global'})
const authStore = useAuthStore()
const configStore = useConfigStore()
const {createNewTasksBulk, findProjectId, ensureLabelsExist, isLoading: loading} = useQuickAddTask()
const showLoading = useDelayedLoading(loading)
const createRelationMutation = useCreateTaskRelationMutation()
const router = useRouter()
const projectList = useProjects()
const currentProjectId = computed(() => Number(router.currentRoute.value.params.projectId ?? authStore.settings.default_project_id))
const currentArea = computed(() => {
	const project = projectList.projects[currentProjectId.value]
	return project?.area_visibility ? project : undefined
})
const selectedTaskType = ref<TaskType>('ordinary')
watch(currentProjectId, () => {
	selectedTaskType.value = 'ordinary'
})

// enable only if we don't have a modal
// onStartTyping(() => {
// 	if (newTaskInput.value === null || document.activeElement === newTaskInput.value) {
// 		return
// 	}
// 	newTaskInput.value.focus()
// })

const taskAdd = ref<HTMLElement | null>(null)
const taskAddHovered = useElementHover(taskAdd)

const errorMessage = ref('')
const expanded = ref(false)
const hasDraft = ref(false)
const detailsButtonLabel = computed(() => {
	if (expanded.value) return 'task.quickAdd.hideDetails'
	if (hasDraft.value) return 'task.quickAdd.reviewDraft'
	return 'task.quickAdd.showDetails'
})
const submitting = ref(false)
const saveUnconfirmed = ref(false)
const projectInput = ref<HTMLSelectElement | null>(null)
const createTask = useCreateTaskMutation()
const writableProjects = computed(() => projectList.projectsArray.filter(project =>
	project.id > 0 && !project.is_archived && (project.max_permission ?? PERMISSIONS.READ) >= PERMISSIONS.READ_WRITE,
))

function emptyDraft() {
	return {
		projectId: 0,
		description: '',
		taskType: 'ordinary' as TaskType,
		effort: null as number | null,
		room: '',
		dueDate: undefined as Date | null | undefined,
		useDateFromTitle: true,
		recommendAfter: null as Date | null,
	}
}

const draft = reactive(emptyDraft())
const draftProject = computed(() => writableProjects.value.find(project => project.id === draft.projectId))
const isPrivateDraftProject = computed(() => draftProject.value?.area_visibility === 'private')
const parsedTitle = computed(() => parseTaskText(
	newTaskTitle.value.trim(),
	authStore.settings.frontend_settings.quick_add_magic_mode,
))
const hasOtherQuickAddSyntax = computed(() => {
	if (!expanded.value) return false
	const parsed = parsedTitle.value
	return parsed.project !== null || parsed.priority !== null || parsed.repeats !== null
		|| parsed.labels.length > 0 || parsed.assignees.length > 0
})
const dateIntent = computed(() => {
	if (!expanded.value || hasOtherQuickAddSyntax.value) return null
	const {text, date} = parsedTitle.value
	return text.trim() && date ? {title: text.trim(), date} : null
})
const expandedDueDate = computed({
	get: () => draft.dueDate === undefined
		? (draft.useDateFromTitle ? dateIntent.value?.date ?? null : null)
		: draft.dueDate,
	set: (date: Date | null) => { draft.dueDate = date },
})


async function toggleDetails() {
	if (submitting.value) return
	expanded.value = !expanded.value
	if (expanded.value) {
		if (!hasDraft.value) {
			draft.projectId = writableProjects.value.some(project => project.id === currentProjectId.value) ? currentProjectId.value : 0
			draft.taskType = selectedTaskType.value
			hasDraft.value = true
		}
		await nextTick()
		projectInput.value?.focus()
	} else {
		await nextTick()
		focusTaskInput()
	}
}

function cancelDetails() {
	if (!submitting.value) void resetDraft()
}

async function resetDraft() {
	newTaskTitle.value = ''
	expanded.value = false
	hasDraft.value = false
	saveUnconfirmed.value = false
	errorMessage.value = ''
	Object.assign(draft, emptyDraft())
	await nextTick()
	focusTaskInput()
}

async function saveDetails() {
	const title = (draft.useDateFromTitle ? dateIntent.value?.title : undefined) ?? newTaskTitle.value.trim()
	if (!title) {
		errorMessage.value = t('project.create.addTitleRequired')
		focusTaskInput()
		return
	}
	if (!draftProject.value) {
		errorMessage.value = t('project.create.addProjectRequired')
		projectInput.value?.focus()
		return
	}
	if (draft.taskType === 'self_care' && !isPrivateDraftProject.value) return
	const dueDate = expandedDueDate.value?.toISOString()
	const description = document.createElement('div')
	description.textContent = draft.description
	try {
		const task = await createTask.mutateAsync({
			title,
			project_id: draft.projectId,
			task_type: draft.taskType,
			description: description.innerHTML.replace(/\n/g, '<br>'),
			effort: draft.effort,
			room: draft.taskType === 'household_chore' && draft.room.trim() ? draft.room : undefined,
			due_date: dueDate,
			reminders: buildDefaultRemindersForQuickAdd(
				taskRemindersFromSettings(authStore.settings.frontend_settings.quick_add_default_reminders),
				dueDate,
			),
			recommend_after: draft.recommendAfter?.toISOString(),
		})
		emit('tasksAdded', [task])
		await resetDraft()
	} catch (cause) {
		// Disable repeat submission when the response cannot establish whether the server wrote the task.
		saveUnconfirmed.value = !(cause instanceof ApiError && cause.status >= 400 && cause.status < 500 && cause.status !== 408)
		errorMessage.value = t(saveUnconfirmed.value ? 'task.quickAdd.saveUnconfirmed' : 'task.quickAdd.saveFailed')
	}
}

async function submit() {
	if (submitting.value || loading.value) return
	if (!expanded.value && hasDraft.value) {
		await toggleDetails()
		return
	}
	if (saveUnconfirmed.value) return
	submitting.value = true
	try {
		errorMessage.value = ''
		if (expanded.value) {
			await saveDetails()
		} else {
			await addTask()
		}
	} finally {
		submitting.value = false
	}
}

function resetEmptyTitleError() {
	if (!newTaskTitle.value && !saveUnconfirmed.value) {
		errorMessage.value = ''
	}
}

async function addTask() {
	if (newTaskTitle.value === '') {
		errorMessage.value = t('project.create.addTitleRequired')
		return
	}
	errorMessage.value = ''

	if (loading.value) {
		return
	}

	const context = captureClientRequestContext()
	const taskTitleBackup = newTaskTitle.value
	// Keyed by the title the task had before quick add magic parsed it. A Map,
	// because a user-entered `__proto__` would corrupt plain-object lookups.
	const createdTasks = new Map<ITask['title'], ITask>()
	const tasksToCreate = parseSubtasksViaIndention(newTaskTitle.value, authStore.settings.frontend_settings.quick_add_magic_mode)

	// We ensure all labels exist prior to passing them down to the create task method
	// In the store it will only ever see one task at a time so there's no way to reliably 
	// check if a new label was created before (because everything happens async).
	const allLabels = tasksToCreate.map(({title}) => getLabelsFromPrefix(title, authStore.settings.frontend_settings.quick_add_magic_mode) ?? [])
	const requestedLabels = [...new Set(allLabels.flat())]
	const {skipped} = await ensureLabelsExist(requestedLabels, context)
	assertClientRequestContext(context)

	// Skipped labels (e.g. link shares may not create them) don't block task creation; just tell the user.
	reportSkippedLabels(skipped)

	const taskType = currentArea.value ? selectedTaskType.value : undefined
	const privateProjectId = currentArea.value?.area_visibility === 'private' ? currentArea.value.id : undefined

	try {
		newTaskTitle.value = ''

		const entries = await Promise.all(tasksToCreate
			.filter(({title}) => title !== '')
			.map(async ({title, project}) => ({
				title,
				task_type: taskType,
				project_id: privateProjectId ?? ((project !== null
					? await findProjectId({project, projectId: 0})
					: currentProjectId.value) || authStore.settings.default_project_id || 0),
				keepProject: privateProjectId !== undefined,
			})))

		// Input like a lone bullet passes the empty check but parses to nothing.
		if (entries.length === 0) {
			newTaskTitle.value = taskTitleBackup
			errorMessage.value = t('project.create.addTitleRequired')
			return
		}

		// Separate from createdTasks: duplicate lines create two tasks but collapse
		// into a single map entry.
		const allCreated: ITask[] = []

		assertClientRequestContext(context)
		const bulk = await createNewTasksBulk(entries)
		entries.forEach(({title}, index) => {
			const task = bulk.tasks[index]
			if (task === null) {
				return
			}
			createdTasks.set(title, task)
			allCreated.push(task)
		})

		const allParentTasks = tasksToCreate.filter(t => t.parent !== null).map(t => t.parent)
		const createRelation = async (t: TaskWithParent) => {
			const createdTask = createdTasks.get(t.title)
			if (typeof createdTask === 'undefined') {
				return
			}

			const isParent = allParentTasks.includes(t.title)
			if (t.parent === null && !isParent) {
				return
			}

			const createdParentTask = createdTasks.get(t.parent ?? '')
			if (typeof createdTask === 'undefined' || typeof createdParentTask === 'undefined') {
				return
			}

			assertClientRequestContext(context)
			const rel = await createRelationMutation.mutateAsync({
				taskId: createdTask.id!,
				other_task_id: createdParentTask.id,
				relation_kind: RELATION_KIND.PARENTTASK,
			})

			return rel
		}

		try {
			await runWrites(tasksToCreate, createRelation, configStore.concurrent_writes)
		} catch (e) {
			// The tasks themselves exist by now — reporting and moving on beats
			// restoring the input and letting the user duplicate all of them.
			error(e)
		}

		assertClientRequestContext(context)
		if (allCreated.length > 0) {
			emit('tasksAdded', allCreated)
		}

		if (bulk.error !== null) {
			newTaskTitle.value = taskTitleBackup
			error(bulk.error)
		}
	} catch (e) {
		newTaskTitle.value = taskTitleBackup
		if (e instanceof Error && e.message === 'NO_PROJECT') {
			errorMessage.value = t('project.create.addProjectRequired')
			return
		}
		throw e
	}
}

function handleEnter(e: KeyboardEvent) {
	// when pressing shift + enter we want to continue as we normally would. Otherwise, we want to create 
	// the new task(s). The vue event modifier don't allow this, hence this method.
	if (e.shiftKey) {
		return
	}

	if (e.isComposing) {
		return
	}

	e.preventDefault()
	if (expanded.value) {
		projectInput.value?.focus()
	} else {
		void submit()
	}
}

function focusTaskInput() {
	newTaskInput.value?.focus()
}

function handleEscape(event: KeyboardEvent) {
	if (event.defaultPrevented || submitting.value) return
	if (expanded.value) {
		event.preventDefault()
		void toggleDetails()
	} else if (event.target === newTaskInput.value) {
		newTaskInput.value?.blur()
	}
}

defineExpose({
	focusTaskInput,
})
</script>

<style lang="scss" scoped>
.task-add,
	// overwrite bulma styles
.task-add .add-task__field {
	margin-block-end: 0;
}

.task-add .add-task__field {
	display: flex;
	justify-content: flex-start;
	gap: .75rem;

	.control {
		flex-shrink: 0;
		margin-block-end: 0;
	}
}

.task-input-wrapper {
	position: relative;
	flex-shrink: 1;
	flex-grow: 1;

	textarea {
		padding-inline: 2.5rem;
	}

	.icon {
		color: var(--grey-300);
	}

	.task-icon, 
	:deep(.quick-add-magic-trigger-btn) {
		position: absolute;
		inset-block-start: .75rem;
	}

	:deep(.quick-add-magic-trigger-btn) {
		inset-inline-end: .75rem;
	}

	.task-icon {
		inset-inline-start: 1rem;
	}
}

.add-task-button {
	block-size: 100% !important;

	@media screen and (max-width: $tablet) {
		.button-text {
			display: none;
		}

		:deep(.icon) {
			margin: 0 !important;
		}
	}
}

.add-task-textarea {
	transition: border-color $transition;
	resize: none;
}

// Adding this class when the textarea has no text prevents the textarea from wrapping the placeholder.
.textarea-empty {
	white-space: nowrap;
	text-overflow: ellipsis;
}

.control .icon {
	transition: all $transition;
	z-index: 4;
}
</style>

<style>
button.show-helper-text {
	inset-inline-end: 0;
}
</style>
