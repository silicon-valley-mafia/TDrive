import {
    GetMemoryLimit as rawGetMemoryLimit,
    SetMemoryLimit as rawSetMemoryLimit,
} from '../../bindings/TDrive/internal/app/app';
import { invokeBackend } from './gateway';

export type MemoryLimitMode = 'auto' | 'low' | 'balanced' | 'high' | 'custom';
export type MemoryLimitPreference = {
    mode: MemoryLimitMode;
    customMiB: number;
};

export function getMemoryLimit() {
    return invokeBackend(rawGetMemoryLimit);
}

export function setMemoryLimit(preference: MemoryLimitPreference) {
    return invokeBackend(rawSetMemoryLimit, preference);
}
