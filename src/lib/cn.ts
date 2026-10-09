import { clsx, type ClassValue } from 'clsx';
import { twMerge } from 'tailwind-merge';

/** Combine class values, letting later Tailwind classes override conflicting earlier ones. */
export function cn(...classes: ClassValue[]): string {
	return twMerge(clsx(classes));
}
