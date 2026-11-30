import { appendFileSync } from 'node:fs'
import { isDeepStrictEqual } from 'node:util'
import { expect } from '@playwright/test'

export function observe(id, operation, expected, actual) {
  if (process.env.CONTRACT_OBSERVATIONS) {
    const result = isDeepStrictEqual(expected, actual) ? 'passed' : 'mismatch'
    appendFileSync(process.env.CONTRACT_OBSERVATIONS, JSON.stringify({ id, operation, expected, actual, result }) + '\n')
  }
  expect(actual).toEqual(expected)
}
