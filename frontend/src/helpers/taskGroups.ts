export type TaskGrouping = 'room' | 'area'

export interface TaskGroup<T> {
	key: string
	// Null when the group holds tasks without a room.
	title: string | null
	tasks: T[]
}

interface GroupableTask {
	room?: string | null
	project_id?: number
}

interface Area {
	id: number
	title: string
}

/**
 * Groups tasks by room, or by the functional area (top-level project) they belong to.
 * Tasks keep their incoming order inside each group. Rooms are matched without regard to case,
 * and tasks with no room come last.
 */
export function groupTasks<T extends GroupableTask>(
	tasks: readonly T[],
	grouping: TaskGrouping,
	areaOf: (projectId: number) => Area | undefined,
): TaskGroup<T>[] {
	const groups = new Map<string, TaskGroup<T>>()
	for (const task of tasks) {
		let key: string
		let title: string | null
		if (grouping === 'room') {
			const room = task.room?.trim() ?? ''
			key = room === '' ? '' : `room:${room.toLocaleLowerCase()}`
			title = room === '' ? null : room
		} else {
			const area = areaOf(task.project_id ?? 0)
			key = area ? `area:${area.id}` : ''
			title = area?.title ?? null
		}
		const group = groups.get(key)
		if (group) {
			group.tasks.push(task)
		} else {
			groups.set(key, {key, title, tasks: [task]})
		}
	}
	return [...groups.values()].sort((a, b) => {
		if (a.title === null) return b.title === null ? 0 : 1
		if (b.title === null) return -1
		return a.title.localeCompare(b.title)
	})
}

interface ProjectLike {
	id?: number
	title: string
	parent_project_id?: number | null
}

/** Walks up to the top-level project, which is the functional area a task belongs to. */
export function topLevelProject(projects: Readonly<Record<number, ProjectLike | undefined>>, projectId: number): Area | undefined {
	let id = projectId
	let project = projects[id]
	const seen = new Set<number>()
	while (project?.parent_project_id && projects[project.parent_project_id] && !seen.has(id)) {
		seen.add(id)
		id = project.parent_project_id
		project = projects[id]
	}
	return project ? {id, title: project.title} : undefined
}
