export const MARVIN_PREVIEW_MAX_BYTES = 5 * 1024 * 1024

const MAX_RECORDS = 10_000
const MAX_SAMPLE_ROWS = 20
const previewedFields = new Set(['db', '_id', '_rev', 'title', 'done', 'dueDate', 'day', 'note'])

type PreviewError = 'invalidJson' | 'unsupportedShape' | 'tooManyRecords'

export interface MarvinPreviewRow {
	title: string
	done: boolean | null
	dueDate: string | null
	scheduledDate: string | null
	hasNote: boolean
}

export interface MarvinPreview {
	totalRecords: number
	taskCount: number
	skippedTasks: number
	otherRecords: number
	unmappedTaskFields: number
	rows: MarvinPreviewRow[]
}

function isRecord(value: unknown): value is Record<string, unknown> {
	return value !== null && typeof value === 'object' && !Array.isArray(value)
}

function calendarDate(value: unknown): string | null | undefined {
	if (value === null || value === undefined || value === '') return null
	if (typeof value !== 'string' || !/^\d{4}-\d{2}-\d{2}$/.test(value)) return undefined
	const date = new Date(`${value}T00:00:00Z`)
	return Number.isFinite(date.getTime()) && date.toISOString().slice(0, 10) === value ? value : undefined
}

export function previewMarvinRecords(json: string): {preview: MarvinPreview} | {error: PreviewError} {
	let input: unknown
	try {
		input = JSON.parse(json.replace(/^\uFEFF/, ''))
	} catch {
		return {error: 'invalidJson'}
	}

	const records = Array.isArray(input) ? input : isRecord(input) && input.db === 'Tasks' ? [input] : null
	if (!records || !records.length) return {error: 'unsupportedShape'}
	if (records.length > MAX_RECORDS) return {error: 'tooManyRecords'}
	if (!records.some(record => isRecord(record) && record.db === 'Tasks')) return {error: 'unsupportedShape'}

	const preview: MarvinPreview = {
		totalRecords: records.length,
		taskCount: 0,
		skippedTasks: 0,
		otherRecords: 0,
		unmappedTaskFields: 0,
		rows: [],
	}
	const seen = new Set<string>()
	for (const record of records) {
		if (!isRecord(record) || record.db !== 'Tasks') {
			preview.otherRecords++
			continue
		}

		const id = typeof record._id === 'string' ? record._id.trim() : ''
		const title = typeof record.title === 'string' ? record.title.trim() : ''
		const dueDate = calendarDate(record.dueDate)
		const scheduledDate = calendarDate(record.day === 'unassigned' ? null : record.day)
		if (!id || !title || seen.has(id) || record.deletedAt || record._deleted
			|| dueDate === undefined || scheduledDate === undefined
			|| (record.done != null && typeof record.done !== 'boolean')
			|| (record.note != null && typeof record.note !== 'string')) {
			preview.skippedTasks++
			continue
		}
		seen.add(id)
		preview.taskCount++
		preview.unmappedTaskFields += Object.keys(record).filter(key => !previewedFields.has(key)).length
		if (preview.rows.length < MAX_SAMPLE_ROWS) {
			preview.rows.push({
				title: title.slice(0, 250),
				done: typeof record.done === 'boolean' ? record.done : null,
				dueDate,
				scheduledDate,
				hasNote: typeof record.note === 'string' && record.note.trim() !== '',
			})
		}
	}
	return {preview}
}
