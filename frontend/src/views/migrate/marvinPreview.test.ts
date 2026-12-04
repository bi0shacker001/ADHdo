import {describe, expect, it} from 'vitest'
import {previewMarvinRecords} from './marvinPreview'

describe('Marvin task record dry run', () => {
	const task = {
		db: 'Tasks',
		_id: 'synthetic-task',
		title: 'Plan the fictional event',
		done: false,
		dueDate: '2028-02-29',
		day: '2028-02-26',
		note: 'Synthetic content remains outside the preview',
		parentId: 'synthetic-project',
		timeEstimate: 3_600_000,
		subtasks: {room: {title: 'Fictional checklist item'}},
	}

	it('keeps deadlines and scheduled dates separate and reports omitted fields', () => {
		const parsed = previewMarvinRecords(JSON.stringify([
			task,
			{...task},
			{...task, _id: 'invalid-date', dueDate: '2027-02-29'},
			{...task, _id: 'trashed', deletedAt: 123},
			{db: 'Categories', _id: 'synthetic-project'},
		]))
		expect(parsed).toEqual({
			preview: {
				totalRecords: 5,
				taskCount: 1,
				skippedTasks: 3,
				otherRecords: 1,
				unmappedTaskFields: 3,
				rows: [{
					title: task.title,
					done: false,
					dueDate: '2028-02-29',
					scheduledDate: '2028-02-26',
					hasNote: true,
				}],
			},
		})
		expect(JSON.stringify(parsed)).not.toContain(task.note)
	})

	it('rejects unknown wrappers, malformed JSON and oversized record counts', () => {
		expect(previewMarvinRecords(JSON.stringify({backup: [task]}))).toEqual({error: 'unsupportedShape'})
		expect(previewMarvinRecords('{')).toEqual({error: 'invalidJson'})
		expect(previewMarvinRecords(JSON.stringify(Array(10_001).fill(task)))).toEqual({error: 'tooManyRecords'})
	})

	it('recognizes a single task and caps the visible sample', () => {
		expect(previewMarvinRecords(JSON.stringify({...task, day: 'unassigned', done: true})))
			.toMatchObject({preview: {taskCount: 1, rows: [{scheduledDate: null, done: true}]}})
		const parsed = previewMarvinRecords(JSON.stringify(Array.from({length: 25}, (_, i) => ({...task, _id: String(i)}))))
		expect(parsed).toMatchObject({preview: {taskCount: 25}})
		expect('preview' in parsed && parsed.preview.rows).toHaveLength(20)
	})
})
