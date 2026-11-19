import type { NewEventGuest } from './receptionbot';

/**
 * Parses RFC 4180 CSV: comma-separated, fields optionally wrapped in double quotes, with `""` as
 * an escaped quote inside a quoted field. Quoted fields may contain commas and newlines.
 */
export function parseCsv(text: string): string[][] {
	const rows: string[][] = [];
	let row: string[] = [];
	let field = '';
	let inQuotes = false;

	// Spreadsheet apps often prepend a byte order mark.
	if (text.startsWith('﻿')) text = text.slice(1);

	for (let i = 0; i < text.length; i++) {
		const char = text[i];
		if (inQuotes) {
			if (char === '"' && text[i + 1] === '"') {
				field += '"';
				i++;
			} else if (char === '"') {
				inQuotes = false;
			} else {
				field += char;
			}
		} else if (char === '"') {
			inQuotes = true;
		} else if (char === ',') {
			row.push(field);
			field = '';
		} else if (char === '\n' || char === '\r') {
			if (char === '\r' && text[i + 1] === '\n') i++;
			row.push(field);
			rows.push(row);
			row = [];
			field = '';
		} else {
			field += char;
		}
	}
	if (field || row.length) {
		row.push(field);
		rows.push(row);
	}
	return rows;
}

export interface GuestCsvResult {
	guests: NewEventGuest[];
	/** Spreadsheet row numbers (header is row 1) skipped because they had no name. */
	skippedRows: number[];
}

/**
 * Reads guests from CSV with a header row containing `Name` and optionally `Email` columns
 * (case-insensitive, in any order). Blank lines are ignored.
 */
export function parseGuestCsv(text: string): GuestCsvResult {
	const [header, ...rows] = parseCsv(text);
	if (!header) throw new Error('The CSV file is empty.');

	const columns = header.map((h) => h.trim().toLowerCase());
	const nameIndex = columns.indexOf('name');
	const emailIndex = columns.indexOf('email');
	if (nameIndex === -1) {
		throw new Error(`The CSV needs a "Name" column; found ${header.join(', ') || 'no columns'}.`);
	}

	const guests: NewEventGuest[] = [];
	const skippedRows: number[] = [];
	rows.forEach((row, i) => {
		if (row.every((cell) => !cell.trim())) return;
		const name = row[nameIndex]?.trim() ?? '';
		const email = (emailIndex === -1 ? '' : row[emailIndex]?.trim()) || null;
		if (name) guests.push({ name, email });
		else skippedRows.push(i + 2);
	});
	return { guests, skippedRows };
}
