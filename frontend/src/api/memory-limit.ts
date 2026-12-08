// The generated Wails bindings are updated by the dedicated CI binding step.
// Resolve these two calls dynamically so the frontend can build before that
// generated diff is copied into its separate bindings-only commit.
import * as appBindings from '../../bindings/TDrive/internal/app/app';
import { invokeBackend } from './gateway';

type AppBinding = (...args: unknown[]) => unknown;
const bindings = appBindings as unknown as Record<string, AppBinding>;

function binding(name: string): AppBinding {
    const value = bindings[name];
    if (typeof value !== 'function') throw new Error(`${name} is unavailable in this build.`);
    return value;
}

export type MemoryLimitMode = 'auto' | 'low' | 'balanced' | 'high' | 'custom';
export type MemoryLimitPreference = {
    mode: MemoryLimitMode;
    customMiB: number;
};

export interface MemoryLimitSettings {
    preference: MemoryLimitPreference;
    physicalMiB: number;
    effectiveMiB: number;
    maxMiB: number;
    minimumCustomMiB: number;
    mobile: boolean;
    ramKnown: boolean;
    reason: string;
}

function asRecord(value: unknown): Record<string, unknown> {
    return value !== null && typeof value === 'object' ? value as Record<string, unknown> : {};
}

function nonNegativeNumber(value: unknown): number {
    const result = Number(value ?? 0);
    return Number.isFinite(result) && result >= 0 ? result : 0;
}

function normalizeMode(value: unknown): MemoryLimitMode {
    return value === 'low' || value === 'balanced' || value === 'high' || value === 'custom'
        ? value
        : 'auto';
}

/** Normalizes Wails' snake_case JSON fields into the frontend's camelCase contract. */
export function normalizeMemoryLimit(value: unknown): MemoryLimitSettings {
    const raw = asRecord(value);
    const preference = asRecord(raw.preference);
    return {
        preference: {
            mode: normalizeMode(preference.mode),
            customMiB: nonNegativeNumber(preference.custom_mib ?? preference.customMiB),
        },
        physicalMiB: nonNegativeNumber(raw.physical_mib ?? raw.physicalMiB),
        effectiveMiB: nonNegativeNumber(raw.effective_mib ?? raw.effectiveMiB),
        maxMiB: nonNegativeNumber(raw.max_mib ?? raw.maxMiB),
        minimumCustomMiB: nonNegativeNumber(raw.minimum_custom_mib ?? raw.minimumCustomMiB),
        mobile: raw.mobile === true,
        ramKnown: raw.ram_known === true || raw.ramKnown === true,
        reason: typeof raw.reason === 'string' ? raw.reason : '',
    };
}

export async function getMemoryLimit(): Promise<MemoryLimitSettings> {
    const value = await invokeBackend(binding('GetMemoryLimit'));
    return normalizeMemoryLimit(value);
}

export async function setMemoryLimit(preference: MemoryLimitPreference): Promise<MemoryLimitSettings> {
    const value = await invokeBackend(binding('SetMemoryLimit'), {
        mode: preference.mode,
        custom_mib: preference.customMiB,
    });
    return normalizeMemoryLimit(value);
}
