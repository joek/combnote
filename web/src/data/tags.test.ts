import { expect, test } from 'vitest'
import { nfcValue } from '../scan/scanners'
import { findTag } from './tags'

const tags = [
  { id: '1', type: 'nfc', value: '04A2B3' },
  { id: '2', type: 'qr', value: 'a17' },
  { id: '3', type: 'manual', value: 'A17' },
] as const

test('a scanned tag must match exactly', () => {
  expect(findTag([...tags], { type: 'nfc', value: '04A2B3' })?.id).toBe('1')
  expect(findTag([...tags], { type: 'qr', value: 'A17' })).toBeUndefined()
  expect(findTag([...tags], { type: 'qr', value: '04A2B3' })).toBeUndefined()
})

test('a value entered by hand finds any tag, in upper or lower case', () => {
  expect(findTag([...tags], { type: 'manual', value: 'a17' })?.id).toBe('3')
  expect(findTag([...tags], { type: 'manual', value: '04a2b3' })?.id).toBe('1')
  expect(findTag([...tags], { type: 'manual', value: 'other' })).toBeUndefined()
})

test('NFC identifiers are stored as upper-case hexadecimal', () => {
  expect(nfcValue('04:a2:b3:ff')).toBe('04A2B3FF')
  expect(nfcValue('')).toBe('')
})
