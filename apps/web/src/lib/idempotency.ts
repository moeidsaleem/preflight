import { v7 as uuidv7 } from 'uuid'

/** One UUIDv7 per user action. Reused verbatim on every retry of that action. */
export const newKey = (): string => uuidv7()
