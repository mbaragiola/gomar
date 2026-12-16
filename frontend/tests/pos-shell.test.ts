import { expect, it } from 'vitest'
import { posDependencies } from '../pos-shell-build'

const chunk = { type: 'chunk' as const, imports: [], isEntry: false, dynamicImports: [] }
const pos = 'chunk-PosRoute-123.js'
const entry = { ...chunk, isEntry: true, imports: ['shared'], dynamicImports: [pos, 'staff'] }

it('caches transitive POS imports once and excludes unrelated routes', () => {
  const files = posDependencies(entry, {
    [pos]: { ...chunk, imports: ['shared', 'catalog'] },
    shared: chunk,
    catalog: { ...chunk, imports: ['storage'] },
    storage: chunk,
    staff: chunk,
  })
  expect([...files]).toEqual(['shared', pos, 'catalog', 'storage'])
})

it('rejects incomplete shells and imports of the unversioned entry', () => {
  expect(() => posDependencies(entry, { shared: chunk })).toThrow('Invalid POS dependency')
  expect(() => posDependencies(entry, { shared: entry, [pos]: chunk })).toThrow('Invalid POS dependency')
})
