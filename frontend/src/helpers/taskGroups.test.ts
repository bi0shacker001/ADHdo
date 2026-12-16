import {describe, expect, it} from 'vitest'

import {groupTasks, topLevelProject} from './taskGroups'

const projects = {
	1: {id: 1, title: 'Home'},
	2: {id: 2, title: 'Upstairs', parent_project_id: 1},
	3: {id: 3, title: 'Work'},
}
const areaOf = (id: number) => topLevelProject(projects, id)

describe('groupTasks', () => {
	const tasks = [
		{id: 1, room: 'Kitchen', project_id: 1},
		{id: 2, room: null, project_id: 3},
		{id: 3, room: ' kitchen ', project_id: 2},
		{id: 4, room: 'Bathroom', project_id: 2},
	]

	it('groups by room without regard to case and puts tasks without a room last', () => {
		const groups = groupTasks(tasks, 'room', areaOf)
		expect(groups.map(group => group.title)).toEqual(['Bathroom', 'Kitchen', null])
		expect(groups[1].tasks.map(task => task.id)).toEqual([1, 3])
	})

	it('groups by functional area, counting subprojects under their top-level project', () => {
		const groups = groupTasks(tasks, 'area', areaOf)
		expect(groups.map(group => group.title)).toEqual(['Home', 'Work'])
		expect(groups[0].tasks.map(task => task.id)).toEqual([1, 3, 4])
	})
})

describe('topLevelProject', () => {
	it('stops on a missing parent and on a loop', () => {
		expect(topLevelProject({5: {id: 5, title: 'Orphan', parent_project_id: 99}}, 5)?.title).toBe('Orphan')
		const loop = {6: {id: 6, title: 'A', parent_project_id: 7}, 7: {id: 7, title: 'B', parent_project_id: 6}}
		expect(topLevelProject(loop, 6)).toBeDefined()
		expect(topLevelProject(projects, 42)).toBeUndefined()
	})
})
